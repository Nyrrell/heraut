// Shapes of the heraut client API (docs/04). Times are Unix milliseconds.

export type Priority = "silent" | "normal" | "urgent";
export type Mode = "normal" | "silent" | "mute";

export interface Category {
  id: number;
  name: string;
  position: number;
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
}

export interface ChannelState extends Channel {
  last_read_id: number;
  last_message_id: number;
  unread: number;
}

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
  image?: { url: string };
  thumbnail?: { url: string };
  fields?: EmbedField[];
}

export interface Message {
  id: number;
  channel_id: number;
  priority: Priority;
  title?: string;
  content?: string;
  content_format: "markdown" | "text";
  embeds: Embed[] | null;
  author_name?: string;
  author_icon?: string;
  click_url?: string;
  created_at: number;
}

export interface Device {
  id: number;
  name: string;
  kind: string;
}

export interface Bootstrap {
  seq: number;
  device: Device;
  categories: Category[];
  channels: ChannelState[];
  channel_settings: Record<string, Mode>;
}

export interface MessagePage {
  messages: Message[];
  more: boolean;
}

export interface ReadState {
  channel_id: number;
  last_read_id: number;
  unread: number;
}

// Events of the log (GET /events, SSE). data depends on the type.
export type HerautEvent =
  | { type: "message.created"; data: { message: Message } }
  | { type: "message.deleted"; data: { id: number; channel_id: number } }
  | { type: "channel.read"; data: ReadState }
  | { type: "channel.created"; data: { channel: Channel } }
  | { type: "channel.deleted"; data: { channel_id: number } }
  | { type: "channel.pruned"; data: { channel_id: number; up_to_id: number } }
  | { type: "category.created"; data: { category: Category } }
  | { type: "category.deleted"; data: { category_id: number } }
  | { type: "settings.updated"; data: { device_id: number; channel_modes: Record<string, Mode> } };

export type EventType = HerautEvent["type"];

export const EVENT_TYPES: EventType[] = [
  "message.created",
  "message.deleted",
  "channel.read",
  "channel.created",
  "channel.deleted",
  "channel.pruned",
  "category.created",
  "category.deleted",
  "settings.updated",
];
