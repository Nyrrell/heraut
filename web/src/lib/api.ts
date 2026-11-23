// Thin wrapper around the client API. The session is the HttpOnly cookie:
// nothing secret is handled here.

import type { Bootstrap, MessagePage, ReadState } from "./types";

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

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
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

  messages: (channelId: number, page: { before?: number; after?: number; limit?: number } = {}) => {
    const q = new URLSearchParams();
    if (page.before) q.set("before", String(page.before));
    if (page.after) q.set("after", String(page.after));
    if (page.limit) q.set("limit", String(page.limit));
    const qs = q.toString();
    return request<MessagePage>("GET", `/api/v1/channels/${channelId}/messages${qs ? "?" + qs : ""}`);
  },

  markRead: (channelId: number, lastReadId: number) =>
    request<ReadState>("PUT", `/api/v1/channels/${channelId}/read`, { last_read_id: lastReadId }),

  readAll: () => request<{ channels: ReadState[] }>("POST", "/api/v1/read-all"),

  deleteMessage: (id: number) => request<void>("DELETE", `/api/v1/messages/${id}`),

  logout: () => request<void>("POST", "/api/v1/auth/logout"),
};

export const LOGIN_URL = "/api/v1/auth/login";
