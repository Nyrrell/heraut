/// <reference lib="webworker" />
// The service worker, written by hand (no Workbox): offline shell, push
// notifications, click on a notification. Built on its own as /sw.js.

import { dismisses, fromMessage, isStale, notificationFor, safePath, type NotificationData, type PushPayload } from "./lib/notify";
import { detect, LANG_CACHE, LANG_ENTRY, translate, type Lang } from "./lib/i18n/core";

const sw = self as unknown as ServiceWorkerGlobalScope;

// The shell cache is renamed by each build: the new service worker then
// installs and drops the old files (the asset names change each build).
const SHELL = "shell-" + __BUILD_ID__;

sw.addEventListener("install", (event) => {
  event.waitUntil(cacheShell());
  void sw.skipWaiting();
});

sw.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      for (const name of await caches.keys()) if (name !== SHELL && name !== LANG_CACHE) await caches.delete(name);
      await sw.clients.claim();
    })(),
  );
});

// cacheShell stores index.html and the files it references.
async function cacheShell(): Promise<void> {
  const cache = await caches.open(SHELL);
  const res = await fetch("/", { cache: "no-cache", credentials: "same-origin" });
  if (!res.ok) return;
  const html = await res.clone().text();
  await cache.put("/", res);
  const assets = [...html.matchAll(/(?:src|href)="(\/(?:assets|icons)\/[^"]+|\/favicon\.svg|\/manifest\.webmanifest)"/g)].map(
    (m) => m[1],
  );
  await cache.addAll([...new Set(assets)]);
}

// Client routes: index.html. The API is never cached here (offline data is
// in IndexedDB, managed by the app).
const APP_ROUTE = /^\/(?:$|c\/|accueil$|settings(?:\/|$)|demo$)/;

sw.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") return;
  const url = new URL(req.url);
  if (url.origin !== sw.location.origin) return;

  if (req.mode === "navigate" && APP_ROUTE.test(url.pathname)) {
    // Network first: a new version shows at once; the shell when offline.
    event.respondWith(
      (async () => {
        try {
          const res = await fetch(req);
          if (res.ok) {
            const copy = res.clone();
            void caches.open(SHELL).then((c) => c.put("/", copy));
          }
          return res;
        } catch {
          return (await caches.match("/")) ?? Response.error();
        }
      })(),
    );
    return;
  }
  if (url.pathname.startsWith("/assets/") || url.pathname.startsWith("/icons/")) {
    // Hashed or stable files: cache first.
    event.respondWith(
      (async () => {
        const hit = await caches.match(req);
        if (hit) return hit;
        const res = await fetch(req);
        if (res.ok) {
          const copy = res.clone();
          void caches.open(SHELL).then((c) => c.put(req, copy));
        }
        return res;
      })(),
    );
  }
});

// --- push ---

sw.addEventListener("push", (event) => {
  event.waitUntil(show(event.data));
});

async function show(data: PushMessageData | null): Promise<void> {
  let p: PushPayload = { v: 1, level: "normal" };
  try {
    if (data) p = data.json() as PushPayload;
  } catch {
    // unreadable: show a generic notification (one must be shown)
  }
  if (p.dis) return dismiss(p);
  if (p.mid && !p.test) {
    const checked = await check(p);
    if (checked === "stale") return discard();
    p = checked;
  }
  const { title, options } = notificationFor(p, await language());
  await sw.registration.showNotification(title, options as NotificationOptions);
}

// check asks the server about the message of a push: whether it is still
// worth showing (a push may wait hours at the push service while the
// browser is closed), and, for a signal push, what it says. Without
// network or session, the push is shown as it came.
async function check(p: PushPayload): Promise<PushPayload | "stale"> {
  const signal = p.ch === undefined;
  try {
    const opts = { credentials: "same-origin", signal: AbortSignal.timeout(5000) } as const;
    const [mr, cr] = await Promise.all([
      fetch(`/api/v1/messages/${p.mid}`, opts),
      signal ? fetch("/api/v1/channels", opts) : null,
    ]);
    if (mr.status === 404) return "stale"; // deleted
    if (!mr.ok) return p;
    const { message, read } = await mr.json();
    if (isStale(message, read)) return "stale";
    if (!signal) return p;
    const channels: { id: number; name: string; slug: string }[] = cr?.ok ? (await cr.json()).channels : [];
    return fromMessage(p, message, channels.find((c) => c.id === message.channel_id));
  } catch {
    return p;
  }
}

// language is the interface's language on this device, kept by the page
// (lib/i18n.svelte.ts); the browser's languages before the page ran.
async function language(): Promise<Lang> {
  try {
    const res = await (await caches.open(LANG_CACHE)).match(LANG_ENTRY);
    const v = res ? await res.text() : "";
    if (v === "en" || v === "fr") return v;
  } catch {
    // no cache: as the browser
  }
  return detect(sw.navigator.languages ?? []);
}

// dismiss closes the channel's notification when its message was read or
// dealt with elsewhere (on the phone, in another browser).
async function dismiss(p: PushPayload): Promise<void> {
  if (p.cid)
    for (const n of await sw.registration.getNotifications({ tag: `channel:${p.cid}` }))
      if (dismisses(n.data as NotificationData | null, p.mid)) n.close();
  await discard();
}

// discard drops a stale push. Browsers require each push to show a
// notification (userVisibleOnly: Chrome shows its own otherwise, Firefox
// cuts the subscription after a few), so a silent one is shown and closed
// at once, under its own tag to leave the channel's notification alone.
async function discard(): Promise<void> {
  const tag = "stale";
  await sw.registration.showNotification("Héraut", {
    body: translate(await language(), "push.alreadyRead"),
    tag,
    silent: true,
    icon: "/icons/icon-192.png",
    badge: "/icons/badge-96.png",
  });
  for (const n of await sw.registration.getNotifications({ tag })) n.close();
}

sw.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const url = safePath((event.notification.data as { url?: string } | null)?.url);
  event.waitUntil(
    (async () => {
      const wins = await sw.clients.matchAll({ type: "window", includeUncontrolled: true });
      const win = wins.find((w) => new URL(w.url).origin === sw.location.origin);
      if (win) {
        // The app navigates without reloading.
        win.postMessage({ type: "navigate", url });
        await win.focus();
        return;
      }
      await sw.clients.openWindow(url);
    })(),
  );
});

// The browser renewed the subscription (rare): register the new one. The
// old one will answer 410 and be disabled by the server.
sw.addEventListener("pushsubscriptionchange", (event) => {
  const e = event as Event & { oldSubscription?: PushSubscription | null; newSubscription?: PushSubscription | null };
  const renew = async () => {
    let sub = e.newSubscription ?? null;
    if (!sub) {
      const key = e.oldSubscription?.options.applicationServerKey;
      if (!key) return;
      sub = await sw.registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
    }
    await fetch("/api/v1/devices/current/transports", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ kind: "webpush", config: sub.toJSON() }),
    });
  };
  (event as ExtendableEvent).waitUntil(renew().catch(() => undefined));
});
