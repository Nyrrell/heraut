// The message as it was sent: the fields of POST /api/v1/messages, to
// copy and send again (a test, a replayed alert). What the server keeps
// to itself stays out: an http button's path, headers and body (it may
// carry credentials) become "https://host/…", to fill in.
import type { Embed, Message, MessageAction } from "./types";

export function messageSource(m: Message, channel: string | undefined, origin: string = location.origin): string {
  const abs = (u: string | undefined) => {
    if (!u) return undefined;
    try {
      return new URL(u, origin).href;
    } catch {
      return u;
    }
  };
  const src: Record<string, unknown> = {};
  if (channel) src.channel = channel;
  if (m.priority !== "normal") src.priority = m.priority;
  if (m.tone) src.tone = m.tone;
  if (m.title) src.title = m.title;
  if (m.author_name) src.sender = m.author_name;
  const avatar = m.author_icon ? abs(m.author_icon) : m.author_emoji;
  if (avatar) src.avatar = avatar;
  if (m.content) src.content = m.content;
  if (m.embeds?.length) src.embeds = m.embeds.map((e) => embedSource(e, abs));
  if (m.click_url) src.click_url = m.click_url;
  if (m.thread_key) src.thread_key = m.thread_key;
  if (m.actions?.length) src.actions = m.actions.map(actionSource);
  return JSON.stringify(src, null, 2);
}

function embedSource(e: Embed, abs: (u: string | undefined) => string | undefined): Embed {
  const out: Embed = { ...e };
  for (const k of ["image", "thumbnail"] as const) {
    const img = e[k];
    if (!img || img.unavailable || !img.url) delete out[k];
    else out[k] = { url: abs(img.url)! };
  }
  if (e.author?.icon_url) out.author = { ...e.author, icon_url: abs(e.author.icon_url) };
  if (e.footer?.icon_url) out.footer = { ...e.footer, icon_url: abs(e.footer.icon_url) };
  return out;
}

function actionSource(a: MessageAction): Record<string, unknown> {
  const out: Record<string, unknown> = { label: a.label };
  if (a.type === "view") {
    out.type = "view";
    out.url = a.url;
  } else {
    const [method, host] = (a.target ?? "").split(" ");
    if (method && method !== "POST") out.method = method;
    out.url = host ? `https://${host}/…` : "…";
  }
  if (a.confirm) out.confirm = true;
  return out;
}
