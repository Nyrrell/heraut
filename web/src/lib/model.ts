// Client state and how events change it. These are plain functions over a
// plain object so they can be tested without a browser; the app wraps the
// object in Svelte's $state.

import { t } from "./i18n.svelte";
import type { Bootstrap, Category, ChannelState, Device, HerautEvent, Message, Mode, ReadState, ThreadMode, UnreadLevel } from "./types";

export interface ChannelMessages {
  messages: Message[]; // ascending ids
  more: boolean; // older messages remain on the server
  // newer: a window around an older message (a search result) is loaded,
  // not the latest page; newer messages remain on the server, and live
  // ones are not added (they would leave a gap).
  newer?: boolean;
}

export interface State {
  seq: number;
  device: Device | null;
  categories: Category[];
  channels: ChannelState[];
  settings: Record<string, Mode>; // this device's overrides, by channel id
  // The threads quieted for every device, by threadModeKey.
  threadModes: Record<string, ThreadMode["mode"]>;
  // Loaded channels only; others are fetched when opened.
  messages: Record<number, ChannelMessages>;
}

export function emptyState(): State {
  return { seq: 0, device: null, categories: [], channels: [], settings: {}, threadModes: {}, messages: {} };
}

// load replaces everything with a bootstrap (first load or resync).
export function load(state: State, b: Bootstrap): void {
  state.seq = b.seq;
  state.device = b.device;
  state.categories = b.categories;
  state.channels = b.channels;
  state.settings = b.channel_settings;
  state.threadModes = {};
  for (const t of b.thread_modes ?? []) state.threadModes[threadModeKey(t.channel_id, t.thread_key)] = t.mode;
  state.messages = {};
}

export const threadModeKey = (channelId: number, threadKey: string) => `${channelId}:${threadKey}`;

// threadMode is the mode of a thread, "" when it follows its channel.
export function threadMode(state: State, channelId: number, threadKey: string | undefined): ThreadMode["mode"] | "" {
  return threadKey ? (state.threadModes[threadModeKey(channelId, threadKey)] ?? "") : "";
}

export function setThreadMode(state: State, channelId: number, threadKey: string, mode: ThreadMode["mode"] | ""): void {
  const k = threadModeKey(channelId, threadKey);
  if (mode) state.threadModes[k] = mode;
  else delete state.threadModes[k];
}

export function channelById(state: State, id: number): ChannelState | undefined {
  return state.channels.find((c) => c.id === id);
}

export function channelBySlug(state: State, slug: string): ChannelState | undefined {
  return state.channels.find((c) => c.slug === slug);
}

// effectiveMode is the device's setting for a channel, else its default.
export function effectiveMode(state: State, ch: ChannelState): Mode {
  return state.settings[String(ch.id)] ?? ch.default_mode;
}

export interface Group {
  category: Category | null; // null: channels without a category, side by side
  channels: ChannelState[];
}

// groups orders the sidebar. Categories and channels without a category
// share one order (positions; at the same one, the channel first); the
// channels of a category follow their own positions. Channels without a
// category next to each other make one group.
export function groups(state: State): Group[] {
  const byPos = <T extends { position: number; id: number }>(a: T, b: T) => a.position - b.position || a.id - b.id;
  const cats = new Map(state.categories.map((c) => [c.id, { category: c, channels: [] as ChannelState[] }]));
  const top: { position: number; id: number; loose: boolean; group?: Group; ch?: ChannelState }[] = [];
  for (const g of cats.values()) top.push({ position: g.category.position, id: g.category.id, loose: false, group: g });
  for (const ch of [...state.channels].sort(byPos)) {
    const g = ch.category_id != null ? cats.get(ch.category_id) : undefined;
    if (g) g.channels.push(ch);
    else top.push({ position: ch.position, id: ch.id, loose: true, ch });
  }
  top.sort((a, b) => a.position - b.position || Number(b.loose) - Number(a.loose) || a.id - b.id);
  const out: Group[] = [];
  for (const t of top) {
    if (t.group) out.push(t.group);
    else if (out.at(-1)?.category === null) out.at(-1)!.channels.push(t.ch!);
    else out.push({ category: null, channels: [t.ch!] });
  }
  return out;
}

// nextPosition is a position after every category and channel: a new one
// goes last, at the top level or in its category.
export function nextPosition(state: State): number {
  return Math.max(-1, ...state.channels.map((c) => c.position), ...state.categories.map((c) => c.position)) + 1;
}

// totalUnread counts unread messages of channels that are not muted.
export function totalUnread(state: State): number {
  return state.channels.reduce((n, ch) => n + (effectiveMode(state, ch) === "mute" ? 0 : ch.unread), 0);
}

// --- loading pages ---

// setLatest stores the first page of a channel.
export function setLatest(state: State, channelId: number, messages: Message[], more: boolean): void {
  state.messages[channelId] = { messages: [...messages], more };
}

// setWindow loads messages around an older one, instead of the latest.
export function setWindow(state: State, channelId: number, messages: Message[], more: boolean, newer: boolean): void {
  state.messages[channelId] = { messages: [...messages], more, newer };
}

// appendNewer adds a newer page after the loaded messages of a window.
export function appendNewer(state: State, channelId: number, newer: Message[], more: boolean): void {
  const cm = state.messages[channelId];
  if (!cm) return;
  const last = cm.messages.at(-1)?.id ?? 0;
  cm.messages = [...cm.messages, ...newer.filter((m) => m.id > last)];
  cm.newer = more;
}

// prependOlder adds an older page in front of the loaded messages.
export function prependOlder(state: State, channelId: number, older: Message[], more: boolean): void {
  const cm = state.messages[channelId];
  if (!cm) return;
  const first = cm.messages[0]?.id ?? Infinity;
  cm.messages = [...older.filter((m) => m.id < first), ...cm.messages];
  cm.more = more;
}

// --- events ---

export type EventResult = "ok" | "refresh"; // refresh: reload the channel list

// applyEvent updates the state for one event of the log. It returns
// "refresh" when the change cannot be computed locally (a retention prune
// changes unread counts the client cannot know).
export function applyEvent(state: State, seq: number, ev: HerautEvent): EventResult {
  if (seq <= state.seq) return "ok"; // already applied
  state.seq = seq;
  switch (ev.type) {
    case "message.created": {
      const m = ev.data.message;
      const ch = channelById(state, m.channel_id);
      if (!ch) return "refresh";
      if (m.id > ch.last_message_id) {
        ch.last_message_id = m.id;
        if (m.id > ch.last_read_id) ch.unread++;
      }
      // A thread follow-up may close (or soften) an unread problem: only
      // the server can tell. Otherwise a new problem can only raise it.
      if (ch.unread_level && m.thread_key) return "refresh";
      const level = problemLevel(m);
      if (level && m.id > ch.last_read_id && ch.unread_level !== "danger") ch.unread_level = level;
      const cm = state.messages[m.channel_id];
      if (cm && !cm.newer && !cm.messages.some((x) => x.id === m.id)) {
        cm.messages.push(m);
        cm.messages.sort((a, b) => a.id - b.id);
      }
      if (cm && m.replaces) {
        for (const old of cm.messages) if (m.replaces.includes(old.id)) old.superseded_by = m.id;
      }
      return "ok";
    }
    case "message.resolved": {
      const m = state.messages[ev.data.channel_id]?.messages.find((x) => x.id === ev.data.id);
      if (m) {
        if (ev.data.resolved_at === null) delete m.resolved_at;
        else m.resolved_at = ev.data.resolved_at;
      }
      // It may close, or reopen, an unread problem.
      const ch = channelById(state, ev.data.channel_id);
      if (ch && ch.unread > 0) return "refresh";
      break;
    }
    case "message.todo": {
      const m = state.messages[ev.data.channel_id]?.messages.find((x) => x.id === ev.data.id);
      if (m) {
        if (ev.data.todo_at === null) delete m.todo_at;
        else m.todo_at = ev.data.todo_at;
      }
      break;
    }
    case "message.action": {
      const m = state.messages[ev.data.channel_id]?.messages.find((x) => x.id === ev.data.id);
      if (m?.actions?.[ev.data.index]) m.actions[ev.data.index] = ev.data.action;
      break;
    }
    case "message.deleted": {
      const { id, channel_id } = ev.data;
      const ch = channelById(state, channel_id);
      const cm = state.messages[channel_id];
      if (cm) {
        cm.messages = cm.messages.filter((m) => m.id !== id);
        // The server unlinks them too: the previous message is the latest again.
        for (const m of cm.messages) if (m.superseded_by === id) delete m.superseded_by;
      }
      if (ch && id > ch.last_read_id && ch.unread > 0) ch.unread--;
      if (ch?.unread_level) return "refresh";
      if (ch && id === ch.last_message_id) {
        // The new last message is only known if the channel is loaded.
        if (!cm) return "refresh";
        ch.last_message_id = cm.messages.at(-1)?.id ?? 0;
      }
      return "ok";
    }
    case "channel.read":
      applyRead(state, ev.data);
      return "ok";
    case "channel.created":
      if (!channelById(state, ev.data.channel.id)) {
        state.channels.push({ ...ev.data.channel, last_read_id: 0, last_message_id: 0, unread: 0 });
      }
      return "ok";
    case "channel.updated": {
      const ch = channelById(state, ev.data.channel.id);
      if (ch) Object.assign(ch, ev.data.channel); // read state is kept
      else state.channels.push({ ...ev.data.channel, last_read_id: 0, last_message_id: 0, unread: 0 });
      return "ok";
    }
    case "channel.deleted":
      state.channels = state.channels.filter((c) => c.id !== ev.data.channel_id);
      delete state.messages[ev.data.channel_id];
      delete state.settings[String(ev.data.channel_id)];
      if (ev.data.merged_into !== undefined) {
        // Its messages moved there: reload that channel and its counters.
        delete state.messages[ev.data.merged_into];
        return "refresh";
      }
      return "ok";
    case "channel.pruned": {
      const cm = state.messages[ev.data.channel_id];
      if (cm) cm.messages = cm.messages.filter((m) => m.id > ev.data.up_to_id);
      return "refresh";
    }
    case "category.created":
      if (!state.categories.some((c) => c.id === ev.data.category.id)) state.categories.push(ev.data.category);
      return "ok";
    case "category.updated": {
      const i = state.categories.findIndex((c) => c.id === ev.data.category.id);
      if (i >= 0) state.categories[i] = ev.data.category;
      else state.categories.push(ev.data.category);
      return "ok";
    }
    case "category.deleted":
      state.categories = state.categories.filter((c) => c.id !== ev.data.category_id);
      for (const ch of state.channels) if (ch.category_id === ev.data.category_id) ch.category_id = null;
      return "ok";
    case "settings.updated":
      if (state.device && ev.data.device_id === state.device.id) state.settings = { ...ev.data.channel_modes };
      return "ok";
    case "thread_mode.updated":
      setThreadMode(state, ev.data.channel_id, ev.data.thread_key, ev.data.mode);
      return "ok";
  }
  return "ok";
}

// applyRead sets a channel's read marker (from an event or an API answer).
export function applyRead(state: State, r: ReadState): void {
  const ch = channelById(state, r.channel_id);
  if (!ch) return;
  ch.last_read_id = r.last_read_id;
  ch.unread = r.unread;
  ch.unread_level = r.unread_level;
}

// problemLevel rates a message as the unread badge does: urgent or error,
// warning, or not a problem.
export function problemLevel(m: Message): UnreadLevel | undefined {
  if (m.priority === "urgent" || m.tone === "error") return "danger";
  if (m.tone === "warning") return "warn";
  return undefined;
}

// refreshChannels takes the channel list of a new bootstrap but keeps the
// loaded messages (used after a prune).
export function refreshChannels(state: State, b: Bootstrap): void {
  state.categories = b.categories;
  state.channels = b.channels;
  state.settings = b.channel_settings;
  for (const id of Object.keys(state.messages)) {
    if (!channelById(state, Number(id))) delete state.messages[Number(id)];
  }
}

// A message as shown in a channel: the latest of its thread, with the
// earlier ones it superseded (oldest first), folded under it.
export interface ThreadItem {
  message: Message;
  earlier: Message[];
}

// threads groups loaded messages (sorted by id) by thread: a superseded
// message goes under the latest loaded message of its chain. One whose
// successor is not loaded (deleted, or on another page) stays alone.
export function threads(messages: Message[]): ThreadItem[] {
  const byId = new Map(messages.map((m) => [m.id, m]));
  const head = (m: Message): Message => {
    let cur = m;
    for (let i = 0; i < 1000 && cur.superseded_by !== undefined; i++) {
      const next = byId.get(cur.superseded_by);
      if (!next) break;
      cur = next;
    }
    return cur;
  };
  const items = new Map<number, ThreadItem>();
  const out: ThreadItem[] = [];
  for (const m of messages) {
    const h = head(m);
    if (h === m) {
      const item = items.get(m.id) ?? { message: m, earlier: [] };
      items.set(m.id, item);
      out.push(item);
    } else {
      const item = items.get(h.id) ?? { message: h, earlier: [] };
      items.set(h.id, item);
      item.earlier.push(m);
    }
  }
  return out;
}

// outage is how long the trouble a resolved thread reports lasted: from
// the first message of its last run of alerts (after any earlier
// resolution) to the resolution. null when the latest message is not a
// resolution (tone success) or nothing went wrong before it.
export function outage(item: ThreadItem): number | null {
  if (item.message.tone !== "success") return null;
  let start: number | null = null;
  for (let i = item.earlier.length - 1; i >= 0 && item.earlier[i].tone !== "success"; i--) {
    start = item.earlier[i].created_at;
  }
  return start === null ? null : item.message.created_at - start;
}

// levelLabel completes a badge's spoken text with its colour's meaning.
export function levelLabel(level: UnreadLevel | undefined): string {
  if (level === "danger") return t("badge.level.danger");
  if (level === "warn") return t("badge.level.warn");
  return "";
}
