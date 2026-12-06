// The client API of the online demo: each route the interface calls,
// answered by the in-page server (server.ts) as heraut would answer it.

import type { Placement } from "../lib/arrange";
import type { Channel, ChannelFields, Message, MessageAction, Mode, Token, TokenFields, Transport } from "../lib/types";
import { DemoServer, HttpError } from "./server";

type Handler = (s: DemoServer, m: RegExpMatchArray, q: URLSearchParams, body: unknown) => unknown;

const now = () => Date.now();

function json(body: unknown): unknown {
  return body;
}

const routes: [string, RegExp, Handler][] = [
  ["GET", /^\/api\/v1\/bootstrap$/, (s) => ({
    seq: s.seq,
    device: { id: 1, name: s.devices[0].name, kind: "web" },
    categories: s.categories,
    channels: s.channelStates(),
    channel_settings: s.modes,
    thread_modes: s.threadModes,
    version: s.version,
    latest_version: "",
  })],
  ["GET", /^\/api\/v1\/auth\/provider$/, () => ({ name: "", oidc: false, password: true })],

  // --- messages ---
  ["GET", /^\/api\/v1\/channels\/(\d+)\/messages$/, (s, m, q) =>
    s.page(Number(m[1]), Number(q.get("before") ?? 0), Number(q.get("after") ?? 0), Math.min(Number(q.get("limit") ?? 50) || 50, 200))],
  ["GET", /^\/api\/v1\/channels\/(\d+)\/timeline$/, (s, m, q) => ({ days: s.timeline(Number(m[1]), Number(q.get("tz") ?? 0)) })],
  ["GET", /^\/api\/v1\/messages\/(\d+)$/, (s, m) => {
    const msg = s.message(Number(m[1]));
    return { message: msg, read: msg.id <= (s.lastRead.get(msg.channel_id) ?? 0) };
  }],
  ["GET", /^\/api\/v1\/messages\/(\d+)\/thread$/, (s, m) => s.thread(Number(m[1]))],
  ["DELETE", /^\/api\/v1\/messages\/(\d+)$/, (s, m) => void s.deleteMessage(Number(m[1]))],
  ["PUT", /^\/api\/v1\/messages\/(\d+)\/resolved$/, (s, m, _q, b) =>
    ({ message: s.resolve(Number(m[1]), !!(b as { resolved: boolean }).resolved, now()) })],
  ["PUT", /^\/api\/v1\/messages\/(\d+)\/todo$/, (s, m, _q, b) => ({ message: s.setTodo(Number(m[1]), !!(b as { todo: boolean }).todo, now()) })],
  ["POST", /^\/api\/v1\/messages\/(\d+)\/actions\/(\d+)$/, (s, m) => {
    // A button's call always succeeds in the demo.
    const msg = s.message(Number(m[1]));
    const index = Number(m[2]);
    const a = msg.actions?.[index];
    if (!a) throw new HttpError(404, "not_found", "action not found");
    const done: MessageAction = { ...a, done_at: now() };
    delete done.error;
    delete done.error_at;
    msg.actions![index] = done;
    s.emit("message.action", { id: msg.id, channel_id: msg.channel_id, index, action: done });
    return { action: done };
  }],
  ["PUT", /^\/api\/v1\/channels\/(\d+)\/read$/, (s, m, _q, b) => {
    const body = b as { last_read_id: number; force?: boolean };
    return s.markRead(Number(m[1]), body.last_read_id, !!body.force);
  }],
  ["POST", /^\/api\/v1\/read-all$/, (s) => ({ channels: s.readAll() })],
  ["GET", /^\/api\/v1\/search$/, (s, _m, q) => s.search(q)],
  ["GET", /^\/api\/v1\/search\/senders$/, (s) => ({ senders: s.senders() })],
  ["GET", /^\/api\/v1\/events$/, (s, _m, q) => {
    const since = Number(q.get("since") ?? 0);
    return { events: s.events.filter((e) => e.seq > since), more: false };
  }],

  // --- home page ---
  ["GET", /^\/api\/v1\/home$/, (s) => s.home(now())],
  ["GET", /^\/api\/v1\/expectations$/, (s) => ({ expectations: s.expectations })],
  ["PUT", /^\/api\/v1\/expectations$/, (s, _m, _q, b) => {
    const e = b as { channel_id: number; thread_key: string; every: string; grace: string };
    s.expectations = s.expectations.filter((x) => !(x.channel_id === e.channel_id && x.thread_key === e.thread_key));
    if (e.every) s.expectations.push({ channel_id: e.channel_id, thread_key: e.thread_key, every: e.every, grace: e.grace, managed: false });
  }],
  ["GET", /^\/api\/v1\/thread-modes$/, (s) => ({ thread_modes: s.threadModes })],
  ["PUT", /^\/api\/v1\/thread-modes$/, (s, _m, _q, b) => {
    const t = b as { channel_id: number; thread_key: string; mode: "silent" | "mute" | "" };
    s.threadModes = s.threadModes.filter((x) => !(x.channel_id === t.channel_id && x.thread_key === t.thread_key));
    if (t.mode) s.threadModes.push({ channel_id: t.channel_id, thread_key: t.thread_key, mode: t.mode });
    s.emit("thread_mode.updated", t);
  }],

  // --- categories and channels ---
  ["POST", /^\/api\/v1\/categories$/, (s, _m, _q, b) => {
    const c = s.addCategory({ ...(b as { name: string; icon: string; position: number }) });
    s.emit("category.created", { category: c });
    return { category: c };
  }],
  ["PATCH", /^\/api\/v1\/categories\/(\d+)$/, (s, m, _q, b) => {
    const c = s.categories.find((c) => c.id === Number(m[1]));
    if (!c) throw new HttpError(404, "not_found", "category not found");
    Object.assign(c, b);
    s.emit("category.updated", { category: c });
    return { category: c };
  }],
  ["DELETE", /^\/api\/v1\/categories\/(\d+)$/, (s, m) => {
    const id = Number(m[1]);
    s.categories = s.categories.filter((c) => c.id !== id);
    for (const ch of s.channels) {
      if (ch.category_id !== id) continue;
      ch.category_id = null;
      s.emit("channel.updated", { channel: ch });
    }
    s.emit("category.deleted", { category_id: id });
  }],
  ["PUT", /^\/api\/v1\/arrangement$/, (s, _m, _q, b) => {
    (b as { items: Placement[] }).items.forEach((it, pos) => {
      if ("category" in it) {
        const c = s.categories.find((c) => c.id === it.category);
        if (c && c.position !== pos) {
          c.position = pos;
          s.emit("category.updated", { category: c });
        }
      } else {
        const ch = s.channel(it.channel);
        if (ch.position !== pos || ch.category_id !== null) {
          Object.assign(ch, { position: pos, category_id: null });
          s.emit("channel.updated", { channel: ch });
        }
      }
    });
  }],
  ["PUT", /^\/api\/v1\/channels\/arrangement$/, (s, _m, _q, b) => {
    const { category_id, channels } = b as { category_id: number | null; channels: number[] };
    channels.forEach((id, pos) => {
      const ch = s.channel(id);
      if (ch.position !== pos || ch.category_id !== category_id) {
        Object.assign(ch, { position: pos, category_id });
        s.emit("channel.updated", { channel: ch });
      }
    });
  }],
  ["POST", /^\/api\/v1\/channels$/, (s, _m, _q, b) => {
    const f = b as ChannelFields;
    if (s.channels.some((c) => c.slug === f.slug)) throw new HttpError(409, "conflict", "slug already used");
    const ch = s.addChannel(f);
    s.emit("channel.created", { channel: ch });
    return { channel: ch };
  }],
  ["PATCH", /^\/api\/v1\/channels\/(\d+)$/, (s, m, _q, b) => {
    const ch = s.channel(Number(m[1]));
    const f = b as Partial<Channel>;
    if (f.slug && s.channels.some((c) => c.slug === f.slug && c.id !== ch.id)) throw new HttpError(409, "conflict", "slug already used");
    Object.assign(ch, f);
    s.emit("channel.updated", { channel: ch });
    return { channel: ch };
  }],
  ["DELETE", /^\/api\/v1\/channels\/(\d+)$/, (s, m) => {
    const id = Number(m[1]);
    s.channel(id);
    s.channels = s.channels.filter((c) => c.id !== id);
    s.messages = s.messages.filter((x) => x.channel_id !== id);
    s.emit("channel.deleted", { channel_id: id });
  }],

  // --- tokens ---
  ["GET", /^\/api\/v1\/tokens$/, (s) => ({ tokens: s.tokens })],
  ["POST", /^\/api\/v1\/tokens$/, (s, _m, _q, b) => {
    const f = b as TokenFields;
    const prefix = Math.random().toString(36).slice(2, 10);
    const t: Token = {
      ...f,
      id: Math.max(0, ...s.tokens.map((t) => t.id)) + 1,
      kind: f.kind ?? "native",
      prefix,
      created_at: now(),
      last_used_at: null,
      revoked_at: null,
      ...(f.kind === "discord" ? { webhook_id: String(Date.now()) } : {}),
    };
    s.tokens.push(t);
    return { token: t, secret: secret(prefix) };
  }],
  ["PATCH", /^\/api\/v1\/tokens\/(\d+)$/, (s, m, _q, b) => ({ token: Object.assign(token(s, m), b) })],
  ["POST", /^\/api\/v1\/tokens\/(\d+)\/revoke$/, (s, m) => ({ token: Object.assign(token(s, m), { revoked_at: now() }) })],
  ["POST", /^\/api\/v1\/tokens\/(\d+)\/regenerate$/, (s, m, _q, b) => {
    const t = token(s, m);
    t.prefix = Math.random().toString(36).slice(2, 10);
    if ((b as { native?: boolean }).native) t.kind = "native";
    return { token: t, secret: secret(t.prefix) };
  }],
  ["DELETE", /^\/api\/v1\/tokens\/(\d+)$/, (s, m) => {
    const t = token(s, m);
    s.tokens = s.tokens.filter((x) => x !== t);
  }],
  ["POST", /^\/api\/v1\/preview$/, (s, _m, q, b) => preview(s, q, String(b ?? ""))],
  ["POST", /^\/api\/v1\/images\/check$/, () => {
    throw new HttpError(400, "image_unreachable", "not available in the demo");
  }],

  // --- devices and notifications ---
  ["GET", /^\/api\/v1\/devices$/, (s) => ({ devices: s.devices })],
  ["PATCH", /^\/api\/v1\/devices\/(\d+)$/, (s, m, _q, b) => void Object.assign(device(s, m), b)],
  ["DELETE", /^\/api\/v1\/devices\/(\d+)$/, (s, m) => void Object.assign(device(s, m), { revoked_at: now() })],
  ["GET", /^\/api\/v1\/devices\/(\d+)\/channel-settings$/, (s, m) => (Number(m[1]) === 1 ? s.modes : {})],
  ["PUT", /^\/api\/v1\/devices\/(\d+)\/channel-settings$/, (s, m, _q, b) => {
    if (Number(m[1]) !== 1) return {};
    for (const [k, v] of Object.entries(b as Record<string, Mode | null>)) {
      if (v === null) delete s.modes[k];
      else s.modes[k] = v;
    }
    s.emit("settings.updated", { device_id: 1, channel_modes: s.modes });
    return s.modes;
  }],
  ["GET", /^\/api\/v1\/devices\/current\/transports$/, () => ({ transports: [] as Transport[] })],
  ["POST", /^\/api\/v1\/presence$/, () => undefined],
  ["POST", /^\/api\/v1\/auth\/logout$/, () => undefined],
];

function token(s: DemoServer, m: RegExpMatchArray): Token {
  const t = s.tokens.find((t) => t.id === Number(m[1]));
  if (!t) throw new HttpError(404, "not_found", "token not found");
  return t;
}

function device(s: DemoServer, m: RegExpMatchArray) {
  const d = s.devices.find((d) => d.id === Number(m[1]));
  if (!d) throw new HttpError(404, "not_found", "device not found");
  return d;
}

function secret(prefix: string): string {
  const rand = Array.from(crypto.getRandomValues(new Uint8Array(24)), (b) => b.toString(36).padStart(2, "0")).join("").slice(0, 43);
  return `ht_${prefix}_${rand}`;
}

// preview reads a native message (heraut's JSON) as the server would, in
// short: the fields the demo's preview needs. The Discord format is not
// simulated.
function preview(s: DemoServer, q: URLSearchParams, text: string) {
  const fail = (message: string, message_fr: string) => ({ error: { code: "invalid_request", message, message_fr }, ignored: [] });
  if (q.get("format") === "discord") {
    return fail("The Discord format is not simulated in the demo.", "Le format Discord n'est pas simulé dans la démo.");
  }
  let raw: Record<string, unknown>;
  try {
    raw = JSON.parse(text) as Record<string, unknown>;
  } catch (e) {
    return fail("invalid JSON: " + (e as Error).message, "JSON invalide : " + (e as Error).message);
  }
  if (typeof raw !== "object" || raw === null || Array.isArray(raw)) return fail("the message must be a JSON object", "le message doit être un objet JSON");
  const known = ["title", "content", "embeds", "priority", "tone", "sender", "avatar", "click_url", "channel", "dedupe_key", "thread_key", "actions"];
  const str = (k: string) => (typeof raw[k] === "string" ? (raw[k] as string) : undefined);
  const channel = s.channels.find((c) => c.slug === str("channel")) ?? s.channels[0];
  const avatar = str("avatar");
  const tone = str("tone");
  const m: Message = {
    id: 0,
    channel_id: channel.id,
    priority: (["silent", "normal", "urgent"].includes(str("priority") ?? "") ? str("priority") : "normal") as Message["priority"],
    ...(tone && ["success", "info", "warning", "error"].includes(tone) ? { tone: tone as Message["tone"] } : {}),
    title: str("title"),
    content: str("content"),
    content_format: "markdown",
    embeds: Array.isArray(raw.embeds) ? (raw.embeds as Message["embeds"]) : null,
    author_name: str("sender"),
    ...(avatar && [...avatar].length <= 2 ? { author_emoji: avatar } : avatar ? { author_icon: avatar } : {}),
    click_url: str("click_url"),
    thread_key: str("thread_key"),
    created_at: now(),
    ...(Array.isArray(raw.actions)
      ? { actions: (raw.actions as MessageAction[]).map((a) => ({ ...a, type: a.type ?? "http", ...(a.type === "view" ? {} : { target: "POST " + hostOf(a.url) }) })) }
      : {}),
  };
  if (!m.title && !m.content && !m.embeds?.length) return fail("a message needs a title, a content or an embed", "un message a besoin d'un titre, d'un contenu ou d'un embed");
  return {
    message: m,
    channel: { id: channel.id, slug: channel.slug, name: channel.name },
    resolve_tone: tone === "auto",
    ignored: Object.keys(raw).filter((k) => !known.includes(k)),
  };
}

function hostOf(u: string | undefined): string {
  try {
    return new URL(u ?? "").host;
  } catch {
    return "";
  }
}

// handle answers one request of the interface, or null when the path is
// not the API's (a file of the page).
export async function handle(s: DemoServer, method: string, url: URL, body: unknown): Promise<Response | null> {
  if (!url.pathname.startsWith("/api/")) return null;
  // A short wait, as a server on the network: the interface shows its
  // loading states as it would.
  await new Promise((r) => setTimeout(r, 40 + Math.random() * 80));
  for (const [verb, re, h] of routes) {
    if (verb !== method) continue;
    const m = url.pathname.match(re);
    if (!m) continue;
    try {
      const out = json(h(s, m, url.searchParams, body));
      if (out === undefined) return new Response(null, { status: 204 });
      return new Response(JSON.stringify(out), { status: 200, headers: { "Content-Type": "application/json" } });
    } catch (e) {
      if (!(e instanceof HttpError)) throw e;
      return new Response(JSON.stringify({ error: { code: e.code, message: e.message } }), {
        status: e.status,
        headers: { "Content-Type": "application/json" },
      });
    }
  }
  return new Response(JSON.stringify({ error: { code: "not_available", message: "Not available in the demo" } }), {
    status: 404,
    headers: { "Content-Type": "application/json" },
  });
}
