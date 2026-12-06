// Shapes of the heraut client API. Times are Unix milliseconds.

export type Priority = "silent" | "normal" | "urgent";
export type Mode = "normal" | "silent" | "mute";

export interface Category {
  id: number;
  name: string;
  icon?: string; // an emoji, "" or missing for none
  position: number;
  managed?: boolean; // declared in a file (heraut admin apply): its name is locked
}

export interface Channel {
  id: number;
  slug: string;
  name: string;
  category_id: number | null;
  icon?: string;
  color: number | null; // 0xRRGGBB
  position: number;
  default_mode: Mode;
  retention_days: number | null;
  retention_count: number | null;
  managed?: boolean; // declared in a file (heraut admin apply): its slug is locked
}

export interface ChannelState extends Channel {
  last_read_id: number;
  last_message_id: number;
  unread: number;
  // The gravest open problem among the unread messages (server side, as
  // the home page's problems): urgent or error, warning, or none.
  unread_level?: UnreadLevel;
}

export type UnreadLevel = "danger" | "warn";

export interface EmbedField {
  name: string;
  value: string;
  inline?: boolean;
}

export interface Embed {
  title?: string;
  url?: string;
  description?: string;
  color?: number;
  timestamp?: string;
  author?: { name: string; url?: string; icon_url?: string };
  footer?: { text: string; icon_url?: string };
  // unavailable: heraut could not download the image (url is then empty).
  image?: { url: string; unavailable?: boolean };
  thumbnail?: { url: string; unavailable?: boolean };
  fields?: EmbedField[];
}

// Tint of a message chosen by the sender (border and background).
export type Tone = "success" | "info" | "warning" | "error";

export interface Message {
  id: number;
  channel_id: number;
  priority: Priority;
  tone?: Tone;
  title?: string;
  content?: string;
  content_format: "markdown" | "text";
  embeds: Embed[] | null;
  author_name?: string;
  author_icon?: string;
  author_emoji?: string;
  click_url?: string;
  // Linked messages: a later message with the same thread key (an alert's
  // "resolved") supersedes this one; replaces lists what it superseded.
  thread_key?: string;
  superseded_by?: number;
  replaces?: number[];
  outage_ms?: number; // on a resolution: how long the alerts lasted
  created_at: number;
  resolved_at?: number; // marked as resolved by hand
  todo_at?: number; // put aside to deal with later ("À traiter")
  actions?: MessageAction[]; // its buttons
}

// A button of a message. An http one is run by the server (its target
// stays there); a view one opens url. done_at greys it; error is the last
// failure (it can be tried again).
export interface MessageAction {
  label: string;
  type: "http" | "view";
  url?: string;
  // An http action: "METHOD host", shown before it runs.
  target?: string;
  confirm?: boolean;
  done_at?: number;
  error?: string;
  error_at?: number;
}

// A search result (GET /api/v1/search): the matched words of the snippet
// are between \x02 and \x03.
export interface SearchHit {
  message: Message;
  snippet?: string;
}

export interface SearchParams {
  q?: string;
  channel?: number;
  tone?: (Tone | "none")[];
  priority?: Priority[];
  sender?: string;
  since?: number;
  until?: number;
  before?: number;
  limit?: number;
}

export interface Device {
  id: number;
  name: string;
  kind: string;
}

// A device as listed in the settings (GET /devices).
export interface DeviceInfo extends Device {
  created_at: number;
  last_seen_at: number | null;
  revoked_at: number | null;
  current: boolean;
  transports: Transport[];
}

export interface Transport {
  id: number;
  device_id: number;
  kind: string;
  rank: number;
  enabled: boolean;
  payload_mode?: PayloadMode; // push transports
  last_ok_at: number | null;
  failures: number;
  disabled_reason?: "gone" | "too_many_failures" | "user";
  created_at: number;
}

// content: the text is in the push; signal: the push only says which
// message to fetch (nothing readable goes through Google or Mozilla).
export type PayloadMode = "content" | "signal";

export type TokenKind = "native" | "gotify" | "discord";

// An ingest token; the secret is only in the creation answer.
export interface Token {
  id: number;
  name: string;
  kind: TokenKind;
  managed?: boolean; // declared in a file (heraut admin apply): read-only
  prefix: string;
  webhook_id?: string;
  default_channel_id: number;
  allow_all: boolean;
  allowed_channels: number[];
  rate_per_min: number;
  default_sender: string;
  default_avatar: string;
  default_priority: Priority | "";
  default_tone: Tone | "";
  created_at: number;
  last_used_at: number | null;
  revoked_at: number | null;
}

// The editable fields of a channel (create and update).
export interface ChannelFields {
  slug: string;
  name: string;
  category_id: number | null;
  icon: string;
  color: number | null;
  position: number;
  default_mode: Mode;
  retention_days: number | null;
  retention_count: number | null;
}

export interface TokenFields {
  name: string;
  kind?: TokenKind; // creation only
  default_channel_id: number;
  allow_all: boolean;
  allowed_channels: number[];
  rate_per_min: number;
  // Defaults of the token's messages ("": none).
  default_sender: string;
  default_avatar: string;
  default_priority: Priority | "";
  default_tone: Tone | "";
}

export interface Bootstrap {
  seq: number;
  device: Device;
  categories: Category[];
  channels: ChannelState[];
  channel_settings: Record<string, Mode>;
  thread_modes?: ThreadMode[]; // missing before v0.6.11
  version?: string; // the server's build version (missing before v0.4.1)
  latest_version?: string; // a newer release, if one is out (since v0.7.7)
}

export interface MessagePage {
  messages: Message[];
  more: boolean;
}

export interface ReadState {
  channel_id: number;
  last_read_id: number;
  unread: number;
  unread_level?: UnreadLevel;
}

// Events of the log (GET /events, SSE). data depends on the type.
export type HerautEvent =
  | { type: "message.created"; data: { message: Message } }
  | { type: "message.deleted"; data: { id: number; channel_id: number } }
  | { type: "message.resolved"; data: { id: number; channel_id: number; resolved_at: number | null } }
  | { type: "message.todo"; data: { id: number; channel_id: number; todo_at: number | null } }
  | { type: "message.action"; data: { id: number; channel_id: number; index: number; action: MessageAction } }
  | { type: "channel.read"; data: ReadState }
  | { type: "channel.created"; data: { channel: Channel } }
  | { type: "channel.updated"; data: { channel: Channel } }
  | { type: "channel.deleted"; data: { channel_id: number; merged_into?: number } }
  | { type: "channel.pruned"; data: { channel_id: number; up_to_id: number } }
  | { type: "category.created"; data: { category: Category } }
  | { type: "category.updated"; data: { category: Category } }
  | { type: "category.deleted"; data: { category_id: number } }
  | { type: "settings.updated"; data: { device_id: number; channel_modes: Record<string, Mode> } }
  | { type: "thread_mode.updated"; data: { channel_id: number; thread_key: string; mode: ThreadMode["mode"] | "" } };

export type EventType = HerautEvent["type"];

export const EVENT_TYPES: EventType[] = [
  "message.created",
  "message.deleted",
  "message.resolved",
  "message.todo",
  "message.action",
  "channel.read",
  "channel.created",
  "channel.updated",
  "channel.deleted",
  "channel.pruned",
  "category.created",
  "category.updated",
  "category.deleted",
  "settings.updated",
  "thread_mode.updated",
];

// One day of a channel's history (GET /channels/{id}/timeline).
export interface TimelineDay {
  date: string; // YYYY-MM-DD, in the browser's time zone
  count: number;
  first_id: number;
}

// The home page (GET /home): quiet channels and threads, problems of the
// last day (one per thread, resolved or not), unread previews.
export interface Quiet {
  channel_id: number;
  thread_key?: string;
  label?: string; // the thread's latest title
  last_at: number;
  every_ms?: number;
  every_months?: number;
  declared: boolean;
  never?: boolean; // declared, nothing received yet (last_at: the declaration)
}
export interface Problem {
  message: Message;
  resolved: boolean;
  resolved_at?: number;
  outage_ms?: number;
  manual?: boolean; // resolved by hand
}
export interface UnreadGroup {
  channel_id: number;
  unread: number;
  messages: Message[]; // the latest few, newest first
}
export interface HomeData {
  todo: Message[]; // put aside, the latest marked first
  quiet: Quiet[];
  problems: Problem[];
  unread: UnreadGroup[];
  recent?: Message[]; // the latest received, read or not, newest first
}

// The notification mode of a thread, for every device: it only quiets
// its channel's (the quieter of both applies).
export interface ThreadMode {
  channel_id: number;
  thread_key: string;
  mode: "silent" | "mute";
}

// A declared rhythm (thread_key "": the channel itself).
export interface Expectation {
  channel_id: number;
  thread_key: string;
  every: string; // "1d", "1mo", "none", "" (learned)
  grace: string;
  managed: boolean;
  last_at?: number; // the series' latest message
}

// The answer of POST /api/v1/preview: the message as it would be shown, or
// the error the API would give. ignored: top-level fields the API skips.
export interface PreviewResult {
  message?: Message;
  channel?: { id: number; slug: string; name: string } | null;
  resolve_tone?: boolean;
  // message_fr: the same in French ("" when the server has no translation).
  error?: { code: string; message: string; field?: string; message_fr?: string };
  ignored: string[];
}
