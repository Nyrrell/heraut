// Thin wrapper around the client API. The session is the HttpOnly cookie:
// nothing secret is handled here.

import { t } from "./i18n.svelte";
import type { Placement } from "./arrange";
import type {
  Bootstrap,
  SearchHit,
  SearchParams,
  Category,
  Channel,
  ChannelFields,
  DeviceInfo,
  Message,
  MessagePage,
  PreviewResult,
  MessageAction,
  Mode,
  PayloadMode,
  ReadState,
  Token,
  TimelineDay,
  HomeData,
  Expectation,
  ThreadMode,
  TokenFields,
  Transport,
} from "./types";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

// Unauthorized is raised on 401: the app then shows the login screen.
export class Unauthorized extends ApiError {}

// A string body is sent as is (the preview's pasted JSON); anything else
// is encoded.
async function request<T>(method: string, path: string, body?: unknown, raw = false): Promise<T> {
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (body !== undefined) {
    init.body = raw ? String(body) : JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  const res = await fetch(path, init);
  if (res.status === 204) return undefined as T;
  let payload: unknown = null;
  try {
    payload = await res.json();
  } catch {
    // empty or non-JSON body
  }
  if (!res.ok) {
    const err = (payload as { error?: { code?: string; message?: string } } | null)?.error;
    const code = err?.code ?? "http_" + res.status;
    const message = err?.message ?? res.statusText;
    if (res.status === 401) throw new Unauthorized(401, code, message);
    throw new ApiError(res.status, code, message);
  }
  return payload as T;
}

export const api = {
  bootstrap: () => request<Bootstrap>("GET", "/api/v1/bootstrap"),
  // How to log in: the OIDC provider's name for its button
  // (HERAUT_OIDC_NAME, "" when not set), whether OIDC is configured, and
  // whether a password is set.
  provider: () => request<{ name: string; oidc: boolean; password: boolean }>("GET", "/api/v1/auth/provider"),
  passwordLogin: (password: string) => request<void>("POST", "/api/v1/auth/password-login", { password }),
  changePassword: (current: string, next: string) =>
    request<{ sessions_closed: number }>("PUT", "/api/v1/auth/password", { current, new: next }),

  messages: (channelId: number, page: { before?: number; after?: number; limit?: number } = {}) => {
    const q = new URLSearchParams();
    if (page.before) q.set("before", String(page.before));
    if (page.after) q.set("after", String(page.after));
    if (page.limit) q.set("limit", String(page.limit));
    const qs = q.toString();
    return request<MessagePage>("GET", `/api/v1/channels/${channelId}/messages${qs ? "?" + qs : ""}`);
  },

  search: (p: SearchParams) => {
    const q = new URLSearchParams();
    if (p.q) q.set("q", p.q);
    if (p.channel) q.set("channel", String(p.channel));
    if (p.tone?.length) q.set("tone", p.tone.join(","));
    if (p.priority?.length) q.set("priority", p.priority.join(","));
    if (p.sender) q.set("sender", p.sender);
    if (p.since) q.set("since", String(p.since));
    if (p.until) q.set("until", String(p.until));
    if (p.before) q.set("before", String(p.before));
    if (p.limit) q.set("limit", String(p.limit));
    return request<{ results: SearchHit[]; more: boolean }>("GET", `/api/v1/search?${q}`);
  },

  thread: (id: number) => request<{ messages: Message[]; more: boolean }>("GET", `/api/v1/messages/${id}/thread`),
  senders: () => request<{ senders: string[] }>("GET", "/api/v1/search/senders"),

  // force moves the marker back too ("mark as unread").
  resolveMessage: (id: number, resolved: boolean) =>
    request<{ message: Message }>("PUT", `/api/v1/messages/${id}/resolved`, { resolved }),
  setTodo: (id: number, todo: boolean) => request<{ message: Message }>("PUT", `/api/v1/messages/${id}/todo`, { todo }),
  runAction: (id: number, index: number) =>
    request<{ action: MessageAction }>("POST", `/api/v1/messages/${id}/actions/${index}`),
  home: () => request<HomeData>("GET", "/api/v1/home"),
  expectations: () => request<{ expectations: Expectation[] }>("GET", "/api/v1/expectations"),
  // every: an interval, "none" (never watched), or "" with grace "" (learned).
  setExpectation: (channelId: number, threadKey: string, every: string, grace = "") =>
    request<void>("PUT", "/api/v1/expectations", { channel_id: channelId, thread_key: threadKey, every, grace }),
  threadModes: () => request<{ thread_modes: ThreadMode[] }>("GET", "/api/v1/thread-modes"),
  // mode "": back to the channel's.
  setThreadMode: (channelId: number, threadKey: string, mode: ThreadMode["mode"] | "") =>
    request<void>("PUT", "/api/v1/thread-modes", { channel_id: channelId, thread_key: threadKey, mode }),
  // Messages per day of a channel, in this browser's days (date scroller).
  timeline: (channelId: number) =>
    request<{ days: TimelineDay[] }>(
      "GET",
      `/api/v1/channels/${channelId}/timeline?tz=${-new Date().getTimezoneOffset()}`,
    ),
  markRead: (channelId: number, lastReadId: number, force = false) =>
    request<ReadState>("PUT", `/api/v1/channels/${channelId}/read`, {
      last_read_id: lastReadId,
      ...(force ? { force: true } : {}),
    }),

  readAll: () => request<{ channels: ReadState[] }>("POST", "/api/v1/read-all"),

  deleteMessage: (id: number) => request<void>("DELETE", `/api/v1/messages/${id}`),

  logout: () => request<void>("POST", "/api/v1/auth/logout"),

  // --- management (step 7) ---

  createCategory: (name: string, icon: string, position: number) =>
    request<{ category: Category }>("POST", "/api/v1/categories", { name, icon, position }),
  updateCategory: (id: number, fields: Partial<Omit<Category, "id">>) =>
    request<{ category: Category }>("PATCH", `/api/v1/categories/${id}`, fields),
  deleteCategory: (id: number) => request<void>("DELETE", `/api/v1/categories/${id}`),

  // Puts channels in a category, in this order.
  arrangeChannels: (categoryId: number, ids: number[]) =>
    request<void>("PUT", "/api/v1/channels/arrangement", { category_id: categoryId, channels: ids }),
  // The top level of the sidebar, in the new order: every category and
  // every channel without a category (declared ones too).
  arrange: (items: Placement[]) => request<void>("PUT", "/api/v1/arrangement", { items }),
  createChannel: (fields: ChannelFields) => request<{ channel: Channel }>("POST", "/api/v1/channels", fields),
  updateChannel: (id: number, fields: Partial<ChannelFields>) =>
    request<{ channel: Channel }>("PATCH", `/api/v1/channels/${id}`, fields),
  deleteChannel: (id: number) => request<void>("DELETE", `/api/v1/channels/${id}`),

  tokens: () => request<{ tokens: Token[] }>("GET", "/api/v1/tokens"),
  // preview validates a message as the API would, without storing it.
  preview: (format: "native" | "discord", text: string, token: number | null) => {
    const q = new URLSearchParams({ format });
    if (token) q.set("token", String(token));
    return request<PreviewResult>("POST", "/api/v1/preview?" + q, text, true);
  },
  // An image URL downloaded by the server as for a message: the path of
  // its copy, or an ApiError image_<reason>.
  checkImage: (url: string) => request<{ path: string }>("POST", "/api/v1/images/check", { url }),
  createToken: (fields: TokenFields) => request<{ token: Token; secret: string }>("POST", "/api/v1/tokens", fields),
  updateToken: (id: number, fields: Partial<TokenFields>) =>
    request<{ token: Token }>("PATCH", `/api/v1/tokens/${id}`, fields),
  revokeToken: (id: number) => request<{ token: Token }>("POST", `/api/v1/tokens/${id}/revoke`),
  // A new secret (shown once), the old one refused at once; native: true also
  // converts a discord token into a heraut one (an old gotify one always is).
  regenerateToken: (id: number, native: boolean) =>
    request<{ token: Token; secret: string }>("POST", `/api/v1/tokens/${id}/regenerate`, { native }),
  deleteToken: (id: number) => request<void>("DELETE", `/api/v1/tokens/${id}`),

  devices: () => request<{ devices: DeviceInfo[] }>("GET", "/api/v1/devices"),
  renameDevice: (id: number, name: string) => request<void>("PATCH", `/api/v1/devices/${id}`, { name }),
  revokeDevice: (id: number) => request<void>("DELETE", `/api/v1/devices/${id}`),
  nativeApp: () =>
    request<{ version_code: number; version_name: string; size: number; url: string }>("GET", "/api/v1/native/app"),
  pairingCode: (kind: "native", deviceName: string) =>
    request<{ code: string; expires_at: number }>("POST", "/api/v1/auth/pairing-codes", { kind, device_name: deviceName }),

  // Per-device notification overrides; null goes back to the default.
  channelSettings: (deviceId: number) =>
    request<Record<string, Mode>>("GET", `/api/v1/devices/${deviceId}/channel-settings`),
  setChannelSettings: (deviceId: number, modes: Record<string, Mode | null>) =>
    request<Record<string, Mode>>("PUT", `/api/v1/devices/${deviceId}/channel-settings`, modes),

  // --- push (step 9), for this device ---

  vapidKey: () => request<{ public_key: string }>("GET", "/api/v1/push/vapid"),
  transports: () => request<{ transports: Transport[] }>("GET", "/api/v1/devices/current/transports"),
  addWebPush: (sub: PushSubscriptionJSON, payloadMode?: PayloadMode) =>
    request<{ transport: Transport }>("POST", "/api/v1/devices/current/transports", {
      kind: "webpush",
      config: payloadMode ? { ...sub, payload_mode: payloadMode } : sub,
    }),
  updateTransport: (id: number, fields: { enabled?: boolean; payload_mode?: PayloadMode }) =>
    request<{ transport: Transport }>("PATCH", `/api/v1/devices/current/transports/${id}`, fields),
  deleteTransport: (id: number) => request<void>("DELETE", `/api/v1/devices/current/transports/${id}`),
  testTransport: (id: number) => request<{ sent: boolean }>("POST", `/api/v1/devices/current/transports/${id}/test`),
  presence: (visible: boolean) => request<void>("POST", "/api/v1/presence", { visible }),
};

// errorText turns an API error into a sentence for the settings forms.
export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    switch (e.code) {
      case "conflict":
        return t("error.conflict");
      case "not_found":
        return t("error.notFound");
      case "in_use":
        return e.message.includes("token") ? t("error.inUse.channel") : t("error.inUse.token");
      case "gone":
        return t("error.gone");
      case "image_private_address":
        return t("error.image.private");
      case "image_svg":
        return t("error.image.svg");
      case "image_not_image":
        return t("error.image.notImage");
      case "image_too_large":
        return t("error.image.tooLarge");
      case "image_status":
        // The server says "the site answered 404".
        return t("error.image.status", { status: e.message.replace("the site answered", t("error.image.answered")) });
      case "image_storage_full":
        return t("error.image.storageFull");
      case "image_bad_url":
        return t("error.image.badUrl");
      case "image_unreachable":
        return t("error.image.unreachable");
      case "unknown_icon":
        return t("error.icon.unknown");
      case "icon_unavailable":
        return t("error.icon.unavailable");
      case "push_failed":
        return t("error.push", { error: e.message });
      case "invalid_request":
      case "invalid_json":
        return t("error.invalid", { error: e.message });
    }
    return e.message || t("error.status", { status: e.status });
  }
  return e instanceof Error ? e.message : String(e);
}

export const LOGIN_URL = "/api/v1/auth/login";
