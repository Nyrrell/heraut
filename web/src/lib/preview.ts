// The message preview (Settings → Aperçu): examples, the draft kept in
// this browser, and what the preview cannot show.

import { localImage } from "./embed";
import type { Message } from "./types";
import { t } from "./i18n.svelte";

export type PreviewFormat = "native" | "discord";

export const FORMATS: PreviewFormat[] = ["native", "discord"];

// example is a message of the format, in the interface's language.
export function example(format: PreviewFormat): string {
  return format === "native" ? nativeExample() : discordExample();
}

function nativeExample(): string {
  return JSON.stringify(
    {
      title: t("preview.example.title"),
      content: t("preview.example.content"),
      tone: "error",
      priority: "urgent",
      thread_key: "nas-backup",
      embeds: [
        {
          fields: [
            { name: t("preview.example.repo"), value: "restic-nas", inline: true },
            { name: t("preview.example.duration"), value: "12 min", inline: true },
          ],
          footer: { text: "restic" },
        },
      ],
    },
    null,
    2,
  );
}

function discordExample(): string {
  return JSON.stringify(
    {
      username: "Gatus",
      content: "",
      embeds: [
        {
          title: t("preview.example.discord.title"),
          description: t("preview.example.discord.description"),
          color: 15158332,
        },
      ],
    },
    null,
    2,
  );
}

// One text for both formats: switching the format checks the same JSON
// the other way.
export interface Draft {
  format: PreviewFormat;
  token: number | null;
  text: string;
}

const KEY = "heraut.preview";

export function emptyDraft(): Draft {
  return { format: "native", token: null, text: "" };
}

// loadDraft reads the draft of this browser; a broken one is dropped.
export function loadDraft(): Draft {
  try {
    const d = JSON.parse(localStorage.getItem(KEY) ?? "null") as Partial<Draft> | null;
    if (!d || typeof d !== "object") return emptyDraft();
    const format: PreviewFormat = d.format === "discord" ? "discord" : "native";
    return {
      format,
      token: typeof d.token === "number" ? d.token : null,
      text: typeof d.text === "string" ? d.text : "",
    };
  } catch {
    return emptyDraft();
  }
}

export function saveDraft(d: Draft): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(d));
  } catch {
    // private mode or storage full: the draft is just not kept
  }
}

// reformat indents a JSON text; null if it is not valid JSON.
export function reformat(text: string): string | null {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return null;
  }
}

// remoteImages counts the images of a message the preview does not show:
// heraut only displays its own copies, made when a message is stored.
export function remoteImages(m: Message, origin: string = location.origin): number {
  const urls = [m.author_icon];
  for (const e of m.embeds ?? []) {
    urls.push(e.author?.icon_url, e.footer?.icon_url, e.thumbnail?.url, e.image?.url);
  }
  return urls.filter((u) => u && !localImage(u, origin)).length;
}

// One token of JSON: a key (a string followed by a colon), a string, a
// number, true/false/null, or punctuation. Anything else stays plain, so
// that a JSON still being typed is coloured as far as it goes.
const JSON_TOKEN =
  /("(?:\\.|[^"\\\n])*"?)(?=\s*:)|("(?:\\.|[^"\\\n])*"?)|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|\b(true|false|null)\b|([{}[\],:])/g;
const TOKEN_CLASS = ["key", "str", "num", "lit", "punct"];

function escapeHtml(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

// highlightJson is the HTML of the editor's coloured layer: the same text,
// each token in a span of its class. A final newline gets a line of its
// own, as in the textarea.
export function highlightJson(text: string): string {
  let out = "";
  let last = 0;
  for (const m of text.matchAll(JSON_TOKEN)) {
    const i = m.index ?? 0;
    out += escapeHtml(text.slice(last, i));
    const group = m.slice(1).findIndex((g) => g !== undefined);
    out += `<span class="${TOKEN_CLASS[group]}">${escapeHtml(m[0])}</span>`;
    last = i + m[0].length;
  }
  return out + escapeHtml(text.slice(last)) + "\n";
}
