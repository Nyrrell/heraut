import { describe, expect, it } from "vitest";
import { dismisses, fromMessage, isStale, notificationFor, safePath } from "./notify";
import { b64ToBytes } from "./push";
import { trim, KEEP } from "./offline";
import { emptyState } from "./model";
import type { Message } from "./types";

describe("notificationFor", () => {
  it("shows a message, one notification per channel", () => {
    const n = notificationFor({
      v: 1, mid: 12, cid: 3, level: "normal", ch: "Sauvegardes", t: "NAS", b: "Terminée", url: "/c/backups/m/12", unread: 1, ts: 5,
    }, "fr");
    expect(n.title).toBe("Sauvegardes");
    expect(n.options).toMatchObject({
      body: "NAS\nTerminée", tag: "channel:3", silent: false, renotify: true, requireInteraction: false,
      timestamp: 5, data: { url: "/c/backups/m/12", mid: 12 },
    });
  });
  it("counts unread messages and applies the level", () => {
    const silent = notificationFor({ v: 1, cid: 3, level: "silent", ch: "Infra", b: "x", unread: 4 }, "fr");
    expect(silent.title).toBe("Infra (4)");
    expect(silent.options.silent).toBe(true);
    expect(silent.options.renotify).toBe(false);
    expect(notificationFor({ v: 1, cid: 3, level: "urgent" }, "fr").options.requireInteraction).toBe(true);
  });
  it("has a fallback for an empty or unreadable push", () => {
    const n = notificationFor({ v: 1, level: "normal" }, "fr");
    expect(n.title).toBe("Héraut");
    expect(n.options.body).toBe("Nouveau message");
    expect(notificationFor({ v: 1, level: "normal" }, "en").options.body).toBe("New message");
    // The test notification is written in the device's language.
    const test = notificationFor({ v: 1, level: "normal", test: true, ch: "Héraut", t: "Notification de test", b: "…" }, "en");
    expect(test.options.body).toBe("Test notification\nNotifications work on this device.");
    expect(n.options.tag).toBeUndefined();
    expect(n.options.data.url).toBe("/");
  });
});

describe("safePath", () => {
  it.each([
    ["/c/a/m/1", "/c/a/m/1"],
    ["//evil.example", "/"],
    ["https://evil.example", "/"],
    ["/\\evil.example", "/"],
    [undefined, "/"],
    ["/\t/evil.example/", "/"],
    ["/\n/evil.example/", "/"],
    ["/\r/evil.example/", "/"],
  ])("%j", (u, want) => expect(safePath(u)).toBe(want));
});

describe("fromMessage", () => {
  it("completes a signal push like the server would", () => {
    const p = fromMessage(
      { v: 1, mid: 7, cid: 2, level: "urgent" },
      { id: 7, channel_id: 2, content: "", embeds: [{ title: "Disque", description: "  plein \n\n à  95 % " + "é".repeat(300) }], created_at: 9 },
      { name: "Infra", slug: "infra" },
    );
    expect(p).toMatchObject({ ch: "Infra", t: "Disque", url: "/c/infra/m/7", ts: 9, level: "urgent" });
    expect(p.b!.startsWith("plein\nà 95 % é")).toBe(true);
    expect([...p.b!].length).toBe(200);
  });
  it("says how long a resolved outage lasted", () => {
    const p = fromMessage({ v: 1, mid: 7, level: "normal" }, { id: 7, channel_id: 2, title: "NAS", content: "ok", outage_ms: 12 * 60_000 });
    expect(p).toMatchObject({ b: "ok", om: 12 * 60_000 });
    expect(notificationFor(p, "fr").options.body).toBe("NAS\nRétabli après 12 min\nok");
    expect(notificationFor({ ...p, om: 26 * 3_600_000 }, "en").options.body).toBe("NAS\nRecovered after 1 d 2 h\nok");
  });
  it("works without the channel", () => {
    expect(fromMessage({ v: 1, mid: 7, level: "normal" }, { id: 7, channel_id: 2, author_name: "Bot" }).url).toBe("/");
  });
});

describe("b64ToBytes", () => {
  it("decodes base64url without padding", () => {
    expect([...b64ToBytes("AQID_-8")]).toEqual([1, 2, 3, 255, 239]);
  });
});

describe("offline trim", () => {
  it("keeps the latest page of each channel", () => {
    const s = emptyState();
    const msgs = Array.from({ length: KEEP + 10 }, (_, i) => ({ id: i + 1 }) as Message);
    s.messages[1] = { messages: msgs, more: false };
    s.messages[2] = { messages: msgs.slice(0, 3), more: false };
    const t = trim(s);
    expect(t.messages[1].messages.length).toBe(KEEP);
    expect(t.messages[1].messages[0].id).toBe(11);
    expect(t.messages[1].more).toBe(true);
    expect(t.messages[2]).toEqual({ messages: msgs.slice(0, 3), more: false });
    expect(s.messages[1].messages.length).toBe(KEEP + 10);
  });
});

describe("dismisses", () => {
  it("closes a notification showing the message or an older one", () => {
    expect(dismisses({ url: "/", mid: 12 }, 12)).toBe(true);
    expect(dismisses({ url: "/", mid: 11 }, 12)).toBe(true);
    expect(dismisses({ url: "/", mid: 13 }, 12)).toBe(false); // a newer message, still unread
    expect(dismisses({ url: "/" }, 12)).toBe(true); // shown before mid was kept
    expect(dismisses({ url: "/", mid: 12 }, undefined)).toBe(false);
  });
});

describe("isStale", () => {
  it("drops a push read elsewhere or whose action was done", () => {
    expect(isStale({}, false)).toBe(false);
    expect(isStale({}, undefined)).toBe(false);
    expect(isStale({}, true)).toBe(true);
    expect(isStale({ actions: [{}, { done_at: null }] }, false)).toBe(false);
    expect(isStale({ actions: [{}, { done_at: 1700000000000 }] }, false)).toBe(true);
  });
});
