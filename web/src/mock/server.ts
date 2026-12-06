// The online demo's server, in the page: the state heraut's store keeps
// (channels, messages, read markers, tokens, devices), the event log, and
// the answers of the client API the interface uses. Its rules mirror
// internal/store in a simpler form; nothing leaves the page.

import type {
  Category,
  Channel,
  ChannelState,
  DeviceInfo,
  Expectation,
  HerautEvent,
  Message,
  Mode,
  Problem,
  Quiet,
  ReadState,
  SearchHit,
  ThreadMode,
  TimelineDay,
  Token,
  UnreadLevel,
} from "../lib/types";

// A message as the demo sends it: what a token would post.
export type Draft = Omit<Message, "id" | "channel_id" | "created_at" | "content_format" | "embeds"> & {
  content_format?: Message["content_format"];
  embeds?: Message["embeds"];
};

export interface StoredEvent {
  seq: number;
  type: HerautEvent["type"];
  data: unknown;
}

type Listener = (e: StoredEvent) => void;

const DAY = 24 * 3600_000;

// The senders' avatars, as their tokens' default avatar would give them:
// the icons the demo has (demo-public/demo-icons).
const AVATARS: Record<string, string> = {
  "Home Assistant": "sh-home-assistant",
  Radarr: "sh-radarr",
  Sonarr: "sh-sonarr",
  qBittorrent: "sh-qbittorrent",
  "Uptime Kuma": "sh-uptime-kuma",
  pve: "si-proxmox",
};

export class HttpError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

const notFound = (what: string) => new HttpError(404, "not_found", what + " not found");

function isProblem(m: Message): boolean {
  return m.priority === "urgent" || m.tone === "error" || m.tone === "warning";
}

export class DemoServer {
  categories: Category[] = [];
  channels: Channel[] = [];
  messages: Message[] = []; // ascending ids
  lastRead = new Map<number, number>();
  tokens: Token[] = [];
  devices: DeviceInfo[] = [];
  // The current device's overrides (channel id → mode).
  modes: Record<string, Mode> = {};
  threadModes: ThreadMode[] = [];
  expectations: Expectation[] = [];
  events: StoredEvent[] = [];
  seq = 0;
  #nextId = 1;
  #nextOther = 100;
  #listeners = new Set<Listener>();
  version: string;

  constructor(version: string) {
    this.version = version;
  }

  // --- events ---

  emit<E extends HerautEvent>(type: E["type"], data: E["data"]): void {
    const e: StoredEvent = { seq: ++this.seq, type, data };
    this.events.push(e);
    for (const l of this.#listeners) l(e);
  }

  listen(l: Listener): () => void {
    this.#listeners.add(l);
    return () => this.#listeners.delete(l);
  }

  // --- channels and messages ---

  channel(id: number): Channel {
    const c = this.channels.find((c) => c.id === id);
    if (!c) throw notFound("channel");
    return c;
  }

  message(id: number): Message {
    const m = this.messages.find((m) => m.id === id);
    if (!m) throw notFound("message");
    return m;
  }

  addCategory(c: Omit<Category, "id">): Category {
    const cat = { ...c, id: this.#nextOther++ };
    this.categories.push(cat);
    return cat;
  }

  addChannel(c: Omit<Channel, "id">): Channel {
    const ch = { ...c, id: this.#nextOther++ };
    this.channels.push(ch);
    this.lastRead.set(ch.id, 0);
    return ch;
  }

  // post stores a message as the ingest API would: a thread key
  // supersedes the thread's previous message, and a success ending a run
  // of alerts records how long it lasted.
  post(channelId: number, d: Draft, at: number, live = true): Message {
    const avatar = !d.author_emoji && !d.author_icon && d.author_name ? AVATARS[d.author_name] : undefined;
    const m: Message = {
      content_format: "markdown",
      embeds: null,
      ...(avatar ? { author_emoji: avatar } : {}),
      ...d,
      id: this.#nextId++,
      channel_id: channelId,
      created_at: at,
    };
    if (m.thread_key) {
      const replaced: number[] = [];
      for (const o of this.messages) {
        if (o.channel_id === channelId && o.thread_key === m.thread_key && o.superseded_by === undefined) {
          o.superseded_by = m.id;
          replaced.push(o.id);
        }
      }
      if (replaced.length) m.replaces = replaced;
      if (m.tone === "success") {
        // Back to the previous resolution: the first alert of the run.
        let first: number | null = null;
        for (let i = this.messages.length - 1; i >= 0; i--) {
          const o = this.messages[i];
          if (o.channel_id !== channelId || o.thread_key !== m.thread_key) continue;
          if (o.tone === "success") break;
          if (isProblem(o)) first = o.created_at;
        }
        if (first !== null) m.outage_ms = at - first;
      }
    }
    this.messages.push(m);
    if (live) this.emit("message.created", { message: m });
    return m;
  }

  // --- read state ---

  #state(ch: Channel): ChannelState {
    const mine = this.messages.filter((m) => m.channel_id === ch.id);
    const read = this.lastRead.get(ch.id) ?? 0;
    const unread = mine.filter((m) => m.id > read);
    return {
      ...ch,
      last_read_id: read,
      last_message_id: mine.length ? mine[mine.length - 1].id : 0,
      unread: unread.length,
      unread_level: this.#level(ch.id, unread),
    };
  }

  // The gravest open problem among the unread messages (unreadLevelSQL).
  #level(channelId: number, unread: Message[]): UnreadLevel | undefined {
    let level = 0;
    for (const m of unread) {
      if (!isProblem(m) || m.resolved_at) continue;
      if (m.thread_key) {
        const later = this.messages.filter((n) => n.channel_id === channelId && n.thread_key === m.thread_key && n.id > m.id);
        if (later.some(isProblem)) continue;
        if (later.length && later[later.length - 1].tone === "success") continue;
      }
      level = Math.max(level, m.priority === "urgent" || m.tone === "error" ? 2 : 1);
    }
    return level === 2 ? "danger" : level === 1 ? "warn" : undefined;
  }

  channelStates(): ChannelState[] {
    return [...this.channels].sort((a, b) => a.position - b.position || a.slug.localeCompare(b.slug)).map((c) => this.#state(c));
  }

  readState(channelId: number): ReadState {
    const s = this.#state(this.channel(channelId));
    return { channel_id: s.id, last_read_id: s.last_read_id, unread: s.unread, unread_level: s.unread_level };
  }

  markRead(channelId: number, lastReadId: number, force: boolean): ReadState {
    const st = this.#state(this.channel(channelId));
    let target = Math.min(Math.max(lastReadId, 0), st.last_message_id);
    if (!force) target = Math.max(target, st.last_read_id);
    const changed = target !== st.last_read_id;
    this.lastRead.set(channelId, target);
    const rs = this.readState(channelId);
    if (changed) this.emit("channel.read", rs);
    return rs;
  }

  readAll(): ReadState[] {
    return this.channelStates()
      .filter((s) => s.last_read_id < s.last_message_id)
      .map((s) => this.markRead(s.id, s.last_message_id, false));
  }

  // --- pages ---

  page(channelId: number, before: number, after: number, limit: number): { messages: Message[]; more: boolean } {
    this.channel(channelId);
    let list = this.messages.filter((m) => m.channel_id === channelId && (!before || m.id < before));
    if (after) {
      list = list.filter((m) => m.id > after);
      const more = list.length > limit;
      return { messages: list.slice(0, limit), more };
    }
    const more = list.length > limit;
    return { messages: list.slice(-limit), more };
  }

  thread(id: number): { messages: Message[]; more: boolean } {
    const m = this.message(id);
    if (!m.thread_key) return { messages: [m], more: false };
    const list = this.messages.filter((o) => o.channel_id === m.channel_id && o.thread_key === m.thread_key);
    return { messages: list.slice(-100), more: list.length > 100 };
  }

  timeline(channelId: number, tzMinutes: number): TimelineDay[] {
    this.channel(channelId);
    const days = new Map<string, TimelineDay>();
    for (const m of this.messages) {
      if (m.channel_id !== channelId) continue;
      const date = new Date(m.created_at + tzMinutes * 60_000).toISOString().slice(0, 10);
      const d = days.get(date);
      if (d) d.count++;
      else days.set(date, { date, count: 1, first_id: m.id });
    }
    return [...days.values()];
  }

  // --- changes to a message ---

  deleteMessage(id: number): void {
    const m = this.message(id);
    this.messages = this.messages.filter((o) => o !== m);
    this.emit("message.deleted", { id, channel_id: m.channel_id });
  }

  resolve(id: number, resolved: boolean, now: number): Message {
    const m = this.message(id);
    if (resolved) m.resolved_at = now;
    else delete m.resolved_at;
    this.emit("message.resolved", { id, channel_id: m.channel_id, resolved_at: m.resolved_at ?? null });
    if (resolved) {
      // It, and the earlier messages of its thread, are dealt with.
      for (const o of this.messages) {
        const same = o === m || (m.thread_key && o.channel_id === m.channel_id && o.thread_key === m.thread_key && o.id <= m.id);
        if (same && o.todo_at) {
          delete o.todo_at;
          this.emit("message.todo", { id: o.id, channel_id: o.channel_id, todo_at: null });
        }
      }
    }
    return m;
  }

  setTodo(id: number, todo: boolean, now: number): Message {
    const m = this.message(id);
    if (todo) m.todo_at = now;
    else delete m.todo_at;
    this.emit("message.todo", { id, channel_id: m.channel_id, todo_at: m.todo_at ?? null });
    return m;
  }

  // --- the home page ---

  problems(since: number): Problem[] {
    const seen = new Set<string>();
    const out: Problem[] = [];
    for (let i = this.messages.length - 1; i >= 0 && out.length < 50; i--) {
      const m = this.messages[i];
      if (m.created_at < since || !isProblem(m)) continue;
      const p: Problem = { message: m, resolved: false };
      if (m.resolved_at) {
        p.resolved = true;
        p.manual = true;
        p.resolved_at = m.resolved_at;
        p.outage_ms = m.resolved_at - m.created_at;
      }
      if (m.thread_key) {
        const key = m.channel_id + "/" + m.thread_key;
        if (seen.has(key)) continue;
        seen.add(key);
        const later = this.messages.filter((n) => n.channel_id === m.channel_id && n.thread_key === m.thread_key && n.id > m.id);
        const last = later[later.length - 1];
        if (last?.tone === "success" && !p.resolved) {
          p.resolved = true;
          p.resolved_at = last.created_at;
          p.outage_ms = last.outage_ms;
        }
      }
      out.push(p);
    }
    return out;
  }

  // quiet: the channels and threads that have sent nothing for longer than
  // usual. A simpler rhythm than internal/rhythm: the median gap of the
  // last messages, at least six of them, mostly not problems; late past
  // twice that gap.
  quiet(now: number): Quiet[] {
    const series = new Map<string, Message[]>();
    for (const m of this.messages) {
      for (const k of [m.channel_id + "/", m.thread_key ? m.channel_id + "/" + m.thread_key : null]) {
        if (k === null) continue;
        const list = series.get(k) ?? [];
        list.push(m);
        series.set(k, list);
      }
    }
    const ignored = new Set(this.expectations.filter((e) => e.every === "none").map((e) => e.channel_id + "/" + e.thread_key));
    const out: Quiet[] = [];
    for (const [k, list] of series) {
      if (ignored.has(k) || list.length < 6) continue;
      const recent = list.slice(-60);
      if (recent.filter(isProblem).length * 2 > recent.length) continue;
      const gaps = recent.slice(1).map((m, i) => m.created_at - recent[i].created_at).sort((a, b) => a - b);
      const every = gaps[Math.floor(gaps.length / 2)];
      // Regular only: most gaps close to the median.
      if (gaps.filter((g) => g > every * 0.7 && g < every * 1.3).length * 3 < gaps.length * 2) continue;
      const last = recent[recent.length - 1];
      if (now - last.created_at < 2 * every) continue;
      const [ch, thread] = [Number(k.split("/")[0]), k.slice(k.indexOf("/") + 1)];
      out.push({
        channel_id: ch,
        ...(thread ? { thread_key: thread, label: last.title || last.author_name || thread } : {}),
        last_at: last.created_at,
        every_ms: Math.round(every / 60_000) * 60_000,
        declared: false,
      });
    }
    // A thread's silence explains its channel's: only the thread.
    return out.filter((q) => q.thread_key || !out.some((o) => o.thread_key && o.channel_id === q.channel_id));
  }

  unreadPreviews(): { channel_id: number; unread: number; messages: Message[] }[] {
    return this.channelStates()
      .filter((s) => s.unread > 0)
      .map((s) => ({
        channel_id: s.id,
        unread: s.unread,
        messages: this.messages
          .filter((m) => m.channel_id === s.id && m.id > s.last_read_id && m.superseded_by === undefined)
          .slice(-3)
          .reverse(),
      }))
      .sort((a, b) => b.messages[0]?.id - a.messages[0]?.id || 0);
  }

  home(now: number) {
    return {
      todo: this.messages.filter((m) => m.todo_at).sort((a, b) => (b.todo_at ?? 0) - (a.todo_at ?? 0)),
      quiet: this.quiet(now),
      problems: this.problems(now - DAY),
      unread: this.unreadPreviews(),
      recent: this.messages.slice(-50).reverse(),
    };
  }

  // --- search ---

  search(p: URLSearchParams): { results: SearchHit[]; more: boolean } {
    const q = (p.get("q") ?? "").trim().toLowerCase();
    const channel = Number(p.get("channel") ?? 0);
    const tones = p.get("tone")?.split(",") ?? [];
    const prios = p.get("priority")?.split(",") ?? [];
    const sender = p.get("sender") ?? "";
    const since = Number(p.get("since") ?? 0);
    const until = Number(p.get("until") ?? 0);
    const before = Number(p.get("before") ?? 0);
    const limit = Number(p.get("limit") ?? 50) || 50;
    const words = q.split(/\s+/).filter(Boolean);
    const hits: SearchHit[] = [];
    for (let i = this.messages.length - 1; i >= 0; i--) {
      const m = this.messages[i];
      if (channel && m.channel_id !== channel) continue;
      if (tones.length && !tones.includes(m.tone ?? "none")) continue;
      if (prios.length && !prios.includes(m.priority)) continue;
      if (sender && m.author_name !== sender) continue;
      if (since && m.created_at < since) continue;
      if (until && m.created_at >= until) continue;
      if (before && m.id >= before) continue;
      const text = [m.title, m.content, ...(m.embeds ?? []).flatMap((e) => [e.title, e.description, ...(e.fields ?? []).map((f) => f.name + " " + f.value)])]
        .filter(Boolean)
        .join(" · ");
      const low = text.toLowerCase();
      if (!words.every((w) => low.includes(w))) continue;
      hits.push({ message: m, ...(words.length ? { snippet: snippet(text, words) } : {}) });
      if (hits.length > limit) break;
    }
    return { results: hits.slice(0, limit), more: hits.length > limit };
  }

  senders(): string[] {
    return [...new Set(this.messages.map((m) => m.author_name).filter((s): s is string => !!s))].sort();
  }
}

// snippet marks the words found (between \x02 and \x03) around the first
// one, as the server's full-text search does.
function snippet(text: string, words: string[]): string {
  const low = text.toLowerCase();
  const at = Math.max(0, low.indexOf(words[0]) - 40);
  let s = (at > 0 ? "…" : "") + text.slice(at, at + 160) + (at + 160 < text.length ? "…" : "");
  for (const w of words) {
    const re = new RegExp(w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "gi");
    s = s.replace(re, (x) => "\x02" + x + "\x03");
  }
  return s;
}
