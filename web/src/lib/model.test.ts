import { describe, expect, it } from "vitest";
import { appendNewer, applyEvent, effectiveMode, emptyState, groups, load, nextPosition, outage, prependOlder, setLatest, setWindow, threadMode, threads, totalUnread, type State } from "./model";
import type { Bootstrap, ChannelState, Message } from "./types";

function chan(id: number, over: Partial<ChannelState> = {}): ChannelState {
  return {
    id, slug: "c" + id, name: "C" + id, category_id: null, color: null, position: id,
    default_mode: "normal", retention_days: null, retention_count: null,
    last_read_id: 0, last_message_id: 0, unread: 0, ...over,
  };
}

function msg(id: number, channel_id: number): Message {
  return { id, channel_id, priority: "normal", content: "m" + id, content_format: "markdown", embeds: null, created_at: id * 1000 };
}

function boot(): State {
  const s = emptyState();
  const b: Bootstrap = {
    seq: 10,
    device: { id: 7, name: "PC", kind: "web" },
    categories: [{ id: 2, name: "Infra", position: 1 }, { id: 1, name: "Maison", position: 0 }],
    channels: [chan(1, { category_id: 2 }), chan(2, { last_read_id: 5, last_message_id: 6, unread: 1 }), chan(3, { category_id: 1, default_mode: "mute", unread: 4 })],
    channel_settings: {},
  };
  load(s, b);
  return s;
}

describe("model", () => {
  it("groups the sidebar", () => {
    const g = groups(boot());
    expect(g.map((x) => x.category?.name ?? null)).toEqual(["Maison", "Infra", null]);
    expect(g[2].channels.map((c) => c.id)).toEqual([2]);
  });

  it("puts channels without a category among the categories", () => {
    const s = boot();
    s.categories = [
      { id: 1, name: "A", position: 1 },
      { id: 2, name: "B", position: 3 },
    ];
    s.channels = [
      chan(10, { position: 1 }), // same position as A: first
      chan(11, { position: 2 }),
      chan(12, { position: 4 }),
      chan(13, { category_id: 1, position: 0 }),
    ];
    expect(groups(s).map((g) => [g.category?.name ?? null, g.channels.map((c) => c.id)])).toEqual([
      [null, [10]],
      ["A", [13]],
      [null, [11]],
      ["B", []],
      [null, [12]],
    ]);
    expect(nextPosition(s)).toBe(5);
  });

  it("does not count muted channels", () => {
    const s = boot();
    expect(totalUnread(s)).toBe(1);
    s.settings["3"] = "normal";
    expect(effectiveMode(s, s.channels[2])).toBe("normal");
    expect(totalUnread(s)).toBe(5);
  });

  it("applies message.created once", () => {
    const s = boot();
    setLatest(s, 2, [msg(6, 2)], false);
    const ev = { type: "message.created", data: { message: msg(8, 2) } } as const;
    expect(applyEvent(s, 11, ev)).toBe("ok");
    expect(applyEvent(s, 11, ev)).toBe("ok"); // replayed: ignored
    const ch = s.channels.find((c) => c.id === 2)!;
    expect(ch.unread).toBe(2);
    expect(ch.last_message_id).toBe(8);
    expect(s.messages[2].messages.map((m) => m.id)).toEqual([6, 8]);
    expect(s.seq).toBe(11);
  });

  it("colours the unread badge by the gravest open problem", () => {
    const s = boot();
    const ch = s.channels.find((c) => c.id === 2)!;
    const created = (seq: number, m: Partial<Message>) =>
      applyEvent(s, seq, { type: "message.created", data: { message: { ...msg(seq, 2), ...m } } });
    expect(created(11, { tone: "info" })).toBe("ok");
    expect(ch.unread_level).toBeUndefined();
    expect(created(12, { tone: "warning" })).toBe("ok");
    expect(ch.unread_level).toBe("warn");
    expect(created(13, { priority: "urgent" })).toBe("ok");
    expect(ch.unread_level).toBe("danger");
    expect(created(14, { tone: "warning" })).toBe("ok"); // does not lower it
    expect(ch.unread_level).toBe("danger");
    // A thread follow-up may close a problem: only the server knows.
    expect(created(15, { tone: "success", thread_key: "web" })).toBe("refresh");
    applyEvent(s, 16, { type: "channel.read", data: { channel_id: 2, last_read_id: 15, unread: 0 } });
    expect(ch.unread_level).toBeUndefined();
  });

  it("asks for a refresh on an unknown channel or a prune", () => {
    const s = boot();
    expect(applyEvent(s, 11, { type: "message.created", data: { message: msg(9, 99) } })).toBe("refresh");
    setLatest(s, 2, [msg(5, 2), msg(6, 2)], false);
    expect(applyEvent(s, 12, { type: "channel.pruned", data: { channel_id: 2, up_to_id: 5 } })).toBe("refresh");
    expect(s.messages[2].messages.map((m) => m.id)).toEqual([6]);
  });

  it("applies deletions and read markers", () => {
    const s = boot();
    setLatest(s, 2, [msg(5, 2), msg(6, 2)], false);
    applyEvent(s, 11, { type: "message.deleted", data: { id: 6, channel_id: 2 } });
    const ch = s.channels.find((c) => c.id === 2)!;
    expect(ch.unread).toBe(0);
    expect(ch.last_message_id).toBe(5);
    applyEvent(s, 12, { type: "channel.read", data: { channel_id: 3, last_read_id: 40, unread: 0 } });
    expect(s.channels.find((c) => c.id === 3)!.unread).toBe(0);
  });

  it("applies channel and category changes", () => {
    const s = boot();
    applyEvent(s, 11, { type: "category.deleted", data: { category_id: 2 } });
    expect(s.channels.find((c) => c.id === 1)!.category_id).toBeNull();
    applyEvent(s, 12, { type: "channel.created", data: { channel: chan(4) } });
    applyEvent(s, 13, { type: "channel.deleted", data: { channel_id: 1 } });
    expect(s.channels.map((c) => c.id).sort()).toEqual([2, 3, 4]);
    applyEvent(s, 14, { type: "settings.updated", data: { device_id: 8, channel_modes: { "2": "mute" } } });
    expect(s.settings).toEqual({});
    applyEvent(s, 15, { type: "settings.updated", data: { device_id: 7, channel_modes: { "2": "mute" } } });
    expect(effectiveMode(s, s.channels.find((c) => c.id === 2)!)).toBe("mute");
  });

  it("follows the threads' modes", () => {
    const s = boot();
    expect(threadMode(s, 2, "nas")).toBe("");
    applyEvent(s, 11, { type: "thread_mode.updated", data: { channel_id: 2, thread_key: "nas", mode: "mute" } });
    expect(threadMode(s, 2, "nas")).toBe("mute");
    expect(threadMode(s, 3, "nas")).toBe("");
    expect(threadMode(s, 2, undefined)).toBe("");
    applyEvent(s, 12, { type: "thread_mode.updated", data: { channel_id: 2, thread_key: "nas", mode: "" } });
    expect(threadMode(s, 2, "nas")).toBe("");
    expect(s.threadModes).toEqual({});
  });

  it("applies updates and keeps the read state", () => {
    const s = boot();
    const { last_read_id, last_message_id, unread, ...fields } = chan(2);
    void [last_read_id, last_message_id, unread];
    applyEvent(s, 11, { type: "channel.updated", data: { channel: { ...fields, slug: "renamed", default_mode: "silent" } } });
    const ch = s.channels.find((c) => c.id === 2)!;
    expect(ch.slug).toBe("renamed");
    expect(ch.default_mode).toBe("silent");
    expect([ch.last_read_id, ch.last_message_id, ch.unread]).toEqual([5, 6, 1]);

    applyEvent(s, 12, { type: "channel.updated", data: { channel: { ...fields, id: 9, slug: "new" } } });
    expect(s.channels.find((c) => c.id === 9)?.unread).toBe(0);

    applyEvent(s, 13, { type: "category.updated", data: { category: { id: 2, name: "Serveurs", position: 5 } } });
    expect(s.categories.find((c) => c.id === 2)?.name).toBe("Serveurs");
    expect(groups(s).map((g) => g.category?.name ?? null)).toEqual(["Maison", null, "Serveurs"]);
  });

  it("prepends older pages without duplicates", () => {
    const s = boot();
    setLatest(s, 2, [msg(5, 2), msg(6, 2)], true);
    prependOlder(s, 2, [msg(3, 2), msg(4, 2), msg(5, 2)], false);
    expect(s.messages[2].messages.map((m) => m.id)).toEqual([3, 4, 5, 6]);
    expect(s.messages[2].more).toBe(false);
  });
});

describe("threads", () => {
  const ids = (s: ReturnType<typeof threads>) => s.map((t) => [t.message.id, t.earlier.map((m) => m.id)]);

  it("folds superseded messages under the latest of their thread", () => {
    const a = { ...msg(1, 2), superseded_by: 3 };
    const b = msg(2, 2);
    const c = { ...msg(3, 2), superseded_by: 4, replaces: [1] };
    const d = { ...msg(4, 2), replaces: [3] };
    expect(ids(threads([a, b, c, d]))).toEqual([
      [2, []],
      [4, [1, 3]],
    ]);
  });

  it("keeps a message alone when its successor is not loaded", () => {
    expect(ids(threads([{ ...msg(1, 2), superseded_by: 9 }, msg(2, 2)]))).toEqual([
      [1, []],
      [2, []],
    ]);
  });

  it("links on message.created and unlinks on deletion", () => {
    const s = boot();
    setLatest(s, 2, [msg(6, 2)], false);
    applyEvent(s, 11, { type: "message.created", data: { message: { ...msg(8, 2), replaces: [6] } } });
    expect(ids(threads(s.messages[2].messages))).toEqual([[8, [6]]]);
    applyEvent(s, 12, { type: "message.deleted", data: { id: 8, channel_id: 2 } });
    expect(ids(threads(s.messages[2].messages))).toEqual([[6, []]]);
  });
});

describe("outage", () => {
  const at = (id: number, min: number, tone?: Message["tone"]): Message => ({ ...msg(id, 2), created_at: min * 60_000, tone });
  it("measures from the first alert of the last run to the resolution", () => {
    // down, up, down, still down, up: the second outage only.
    const item = { message: at(5, 50, "success"), earlier: [at(1, 0, "error"), at(2, 5, "success"), at(3, 20, "error"), at(4, 30, "error")] };
    expect(outage(item)).toBe(30 * 60_000);
  });
  it("is null without a resolution or an alert before it", () => {
    expect(outage({ message: at(2, 10, "error"), earlier: [at(1, 0, "error")] })).toBeNull();
    expect(outage({ message: at(2, 10, "success"), earlier: [at(1, 0, "success")] })).toBeNull();
  });
});

describe("channel merge", () => {
  it("drops the source and reloads the target", () => {
    const s = boot();
    setLatest(s, 1, [msg(3, 1)], false);
    setLatest(s, 2, [msg(6, 2)], false);
    expect(applyEvent(s, 11, { type: "channel.deleted", data: { channel_id: 1, merged_into: 2 } })).toBe("refresh");
    expect(s.channels.some((c) => c.id === 1)).toBe(false);
    expect(s.messages[1]).toBeUndefined();
    expect(s.messages[2]).toBeUndefined();
  });
});

describe("windows around an old message", () => {
  it("keeps live messages out of a window and goes on with newer pages", () => {
    const s = boot();
    setWindow(s, 2, [msg(3, 2), msg(4, 2)], true, true);
    applyEvent(s, 11, { type: "message.created", data: { message: msg(9, 2) } });
    expect(s.messages[2].messages.map((m) => m.id)).toEqual([3, 4]); // no gap
    expect(s.channels.find((c) => c.id === 2)!.last_message_id).toBe(9);
    appendNewer(s, 2, [msg(4, 2), msg(5, 2)], false);
    expect(s.messages[2].messages.map((m) => m.id)).toEqual([3, 4, 5]);
    expect(s.messages[2].newer).toBe(false);
  });
});
