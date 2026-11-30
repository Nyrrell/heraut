// The translation tables and how to read them, without runes: the service
// worker uses this too (lib/notify). The interface goes through
// lib/i18n.svelte.ts, which follows the chosen language.

import { en, type Key, type Message } from "./en";
import { fr } from "./fr";

export type Lang = "en" | "fr";
export type { Key, Message };
export type Params = Record<string, string | number>;

const tables: Record<Lang, Record<Key, Message>> = { en, fr };

// detect picks the first of the user's languages that the interface has;
// English when none is.
export function detect(languages: readonly string[]): Lang {
  for (const l of languages) {
    const base = l.toLowerCase().split("-")[0];
    if (base === "fr" || base === "en") return base;
  }
  return "en";
}

// format fills a message: {name} takes params.name; a plural message picks
// its form from params.count, by the language's rules (French: 0 and 1
// are singular).
export function format(lang: Lang, m: Message, params?: Params): string {
  let s: string;
  if (typeof m === "string") s = m;
  else {
    const n = Number(params?.count ?? 0);
    s = new Intl.PluralRules(lang).select(n) === "one" ? m.one : m.other;
  }
  if (!params) return s;
  return s.replace(/\{(\w+)\}/g, (all, k: string) => (k in params ? String(params[k]) : all));
}

// translate is the text of key in lang.
export function translate(lang: Lang, key: Key, params?: Params): string {
  return format(lang, tables[lang][key] ?? en[key], params);
}

// duration writes a length of time briefly: "moins d'une minute",
// "12 min", "2 h 05", "3 j 4 h" ("less than a minute", …, "3 d 4 h").
export function duration(lang: Lang, ms: number): string {
  const min = Math.floor(ms / 60_000);
  if (min < 1) return translate(lang, "duration.underMinute");
  if (min < 60) return translate(lang, "duration.minutes", { m: min });
  const h = Math.floor(min / 60);
  if (h < 24) return translate(lang, "duration.hours", { h, m: String(min % 60).padStart(2, "0") });
  const d = Math.floor(h / 24);
  return h % 24 ? translate(lang, "duration.daysHours", { d, h: h % 24 }) : translate(lang, "duration.days", { d });
}

// The service worker cannot read the page's storage: the page keeps the
// language it shows in this cache entry, read by the service worker for
// its notifications.
export const LANG_CACHE = "heraut-prefs";
export const LANG_ENTRY = "/lang";
