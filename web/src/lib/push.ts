// Web Push in the page: service worker registration, subscription, and
// presence reports (no push while the app is on screen).

import { t } from "./i18n.svelte";
import { api } from "./api";
import { DEMO } from "./demo";
import type { PayloadMode, Transport } from "./types";

// This browser's choice, kept across sessions: "on" or "off".
const CHOICE = "heraut.push";
// The endpoint last registered with the server.
const ENDPOINT = "heraut.push.endpoint";

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // private mode: the choice is not remembered
  }
}

export function supported(): boolean {
  return "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
}

// registerWorker installs /sw.js. Only in a build: the dev server does not
// serve it (test push with `make build` and the binary).
export async function registerWorker(): Promise<void> {
  // Nor in the online demo: no push without a server.
  if (!("serviceWorker" in navigator) || !import.meta.env.PROD || DEMO) return;
  try {
    await navigator.serviceWorker.register("/sw.js", { scope: "/" });
  } catch {
    // no service worker: no offline shell nor push, the app still works
  }
}

export function b64ToBytes(s: string): Uint8Array<ArrayBuffer> {
  const b64 = s.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((s.length + 3) % 4);
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function sameKey(key: ArrayBuffer | null, b64: string): boolean {
  if (!key) return false;
  const a = new Uint8Array(key);
  const b = b64ToBytes(b64);
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

export class PushError extends Error {}

// enable asks for the permission (from a click), subscribes and registers
// the subscription. fresh drops an existing subscription first (expired).
export async function enable(mode?: PayloadMode, fresh = false): Promise<Transport> {
  if (!supported()) throw new PushError(t("push.error.unsupported"));
  const perm = await Notification.requestPermission();
  if (perm !== "granted") {
    throw new PushError(
      perm === "denied" ? t("push.error.blocked") : t("push.error.notGranted"),
    );
  }
  const reg = await navigator.serviceWorker.ready;
  const { public_key } = await api.vapidKey();
  let sub = await reg.pushManager.getSubscription();
  // Made with another server key (vapid.pem replaced) or expired: renew.
  if (sub && (fresh || !sameKey(sub.options.applicationServerKey, public_key))) {
    await sub.unsubscribe();
    sub = null;
  }
  sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64ToBytes(public_key) });
  const { transport } = await api.addWebPush(sub.toJSON(), mode);
  write(CHOICE, "on");
  write(ENDPOINT, sub.endpoint);
  return transport;
}

// disable unsubscribes this browser and removes its push transports.
export async function disable(transports: Transport[]): Promise<void> {
  write(CHOICE, "off");
  write(ENDPOINT, null);
  for (const t of transports) if (t.kind === "webpush") await api.deleteTransport(t.id);
  if (!supported()) return;
  const reg = await navigator.serviceWorker.getRegistration();
  await (await reg?.pushManager.getSubscription())?.unsubscribe();
}

export function chosen(): boolean {
  return read(CHOICE) === "on";
}

// ensure runs at each start: when this browser chose push, it registers
// the subscription again if the server lost it (expired, new login) or if
// the browser renewed it. A transport paused by the user stays paused.
export async function ensure(): Promise<void> {
  if (!supported() || !chosen() || Notification.permission !== "granted") return;
  const reg = await navigator.serviceWorker.ready;
  const sub = await reg.pushManager.getSubscription();
  const t = (await api.transports()).transports.find((t) => t.kind === "webpush");
  if (t && !t.enabled && t.disabled_reason === "user") return;
  if (sub && t?.enabled && read(ENDPOINT) === sub.endpoint) return;
  await enable(t?.payload_mode, t?.disabled_reason === "gone");
}

// --- presence ---

const PRESENCE_EVERY = 30_000; // below the server's 70 s

function report(visible: boolean): void {
  // keepalive: the report leaves even if the page is being closed.
  void fetch("/api/v1/presence", {
    method: "POST",
    credentials: "same-origin",
    keepalive: true,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ visible }),
  }).catch(() => undefined);
}

// trackPresence tells the server when the app is on screen, so it does not
// push what the open app already shows.
export function trackPresence(): () => void {
  let timer: ReturnType<typeof setInterval> | null = null;
  const update = () => {
    const visible = document.visibilityState === "visible";
    report(visible);
    if (timer) clearInterval(timer);
    timer = visible ? setInterval(() => report(true), PRESENCE_EVERY) : null;
  };
  document.addEventListener("visibilitychange", update);
  window.addEventListener("pagehide", () => report(false));
  update();
  return () => {
    document.removeEventListener("visibilitychange", update);
    if (timer) clearInterval(timer);
  };
}
