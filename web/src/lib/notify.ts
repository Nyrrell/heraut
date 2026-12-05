// What the service worker shows for a push. Pure functions, shared by
// nothing else (the service worker is bundled on its own).

import { duration, translate, type Lang } from "./i18n/core";

export type Level = "silent" | "normal" | "urgent";

// The push payload, version 1 (internal/delivery/payload.go). In signal mode
// only v, mid, cid and level are set.
export interface PushPayload {
  v: number;
  mid?: number;
  cid?: number;
  level: Level;
  ch?: string;
  t?: string;
  b?: string;
  url?: string;
  unread?: number;
  ts?: number;
  test?: boolean;
  // How long the alert this message resolves lasted: the notification
  // starts with "Recovered after …", written here in the device's language.
  om?: number;
  // Messages superseded by this one (same thread). Web notifications are
  // one per channel (tag), so the new one already takes their place.
  rp?: number[];
  // A dismiss push: the messages of channel cid up to mid were read or
  // dealt with elsewhere (delivery.DismissPayload).
  dis?: boolean;
}

// Options of showNotification; some are missing from TypeScript's DOM
// types (renotify, timestamp).
export interface ShowOptions {
  body: string;
  tag?: string;
  silent: boolean;
  renotify: boolean;
  requireInteraction: boolean;
  icon: string;
  badge: string;
  timestamp?: number;
  data: NotificationData;
}

// What a notification keeps: its link, and its message for dismiss pushes.
export interface NotificationData {
  url: string;
  mid?: number;
}

export const BODY_MAX = 200;

export function messageURL(slug: string, id: number): string {
  return `/c/${slug}/m/${id}`;
}

// notificationFor turns a payload into a notification. One notification
// per channel (tag): a new message replaces the previous one, and the
// title counts the unread messages.
export function notificationFor(p: PushPayload, lang: Lang): { title: string; options: ShowOptions } {
  const name = p.ch ?? "Héraut";
  const title = p.unread && p.unread > 1 ? `${name} (${p.unread})` : name;
  const recovered = p.om !== undefined ? translate(lang, "push.recoveredAfter", { duration: duration(lang, p.om) }) : "";
  const text = p.test
    ? [translate(lang, "push.test.title"), translate(lang, "push.test.body")]
    : [p.t, recovered, p.b];
  const body = text.filter((s) => s).join("\n") || translate(lang, "push.newMessage");
  const tag = p.cid ? `channel:${p.cid}` : p.test ? "test" : undefined;
  return {
    title,
    options: {
      body,
      tag,
      silent: p.level === "silent",
      // A replacement makes a sound again, unless the message is silent.
      renotify: !!tag && p.level !== "silent",
      requireInteraction: p.level === "urgent",
      icon: "/icons/icon-192.png",
      badge: "/icons/badge-96.png",
      timestamp: p.ts,
      data: { url: safePath(p.url), mid: p.mid },
    },
  };
}

// safePath keeps same-origin paths only: a click never leaves heraut.
export function safePath(u: string | undefined): string {
  if (!u || !u.startsWith("/") || u.startsWith("//") || u.includes("\\") || /[\u0000-\u001f\u007f]/.test(u)) return "/";
  // URL parsing drops tabs and newlines: check what it really resolves to.
  const base = "https://heraut.invalid";
  try {
    return new URL(u, base).origin === base ? u : "/";
  } catch {
    return "/";
  }
}

interface MessageLike {
  id: number;
  channel_id: number;
  title?: string | null;
  content?: string | null;
  author_name?: string | null;
  embeds?: { title?: string; description?: string }[] | null;
  created_at?: number;
  outage_ms?: number;
}

// dismisses tells whether a dismiss push up to message upTo closes a
// notification: it shows that message or an older one (a notification
// shown before versions that kept the message closes too).
export function dismisses(data: Partial<NotificationData> | null | undefined, upTo: number | undefined): boolean {
  return upTo !== undefined && (data?.mid === undefined || data.mid <= upTo);
}

// isStale tells whether a push arrived too late: its message was read
// elsewhere, or one of its actions was done (same cases as the dismiss
// event of the Android stream; a deleted message answers 404).
export function isStale(m: { actions?: { done_at?: number | null }[] | null }, read: boolean | undefined): boolean {
  return read === true || !!m.actions?.some((a) => a.done_at != null);
}

// fromMessage completes a signal payload with the message fetched from
// the server (same choices as delivery.BuildPayload).
export function fromMessage(p: PushPayload, m: MessageLike, channel?: { name: string; slug: string }): PushPayload {
  const e = m.embeds?.[0];
  const title = m.title || e?.title || m.author_name || "";
  const raw = m.content || e?.description || "";
  const body = raw
    .split("\n")
    .map((l) => l.split(/\s+/).filter(Boolean).join(" "))
    .filter(Boolean)
    .join("\n");
  const chars = [...body];
  return {
    ...p,
    ch: channel?.name,
    t: title,
    b: chars.length > BODY_MAX ? chars.slice(0, BODY_MAX - 1).join("").trim() + "…" : body,
    url: channel ? messageURL(channel.slug, m.id) : "/",
    ts: m.created_at,
    om: m.outage_ms,
  };
}
