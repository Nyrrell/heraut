// The language of the interface: English or French, chosen per device
// (Réglages → Apparence → Langue) and kept in this browser. "auto" follows
// the browser's (or the phone's) languages. t() reads the current language
// from a rune: a template that calls it is redrawn when it changes.

import { detect, LANG_CACHE, LANG_ENTRY, translate, type Key, type Lang, type Params } from "./i18n/core";

export { detect, format } from "./i18n/core";
export type { Key, Lang, Params };
export type LangPref = "auto" | Lang;
// The clock: 24 h or 12 h; "auto" follows the system's region.
export type ClockPref = "auto" | "24" | "12";

const KEY = "heraut.language";
const CLOCK_KEY = "heraut.clock";

function systemLanguages(): readonly string[] {
  return typeof navigator === "undefined" ? [] : navigator.languages?.length ? navigator.languages : [navigator.language ?? ""];
}

function loadPref(): LangPref {
  try {
    const v = localStorage.getItem(KEY);
    return v === "en" || v === "fr" ? v : "auto";
  } catch {
    return "auto";
  }
}

function resolve(pref: LangPref): Lang {
  return pref === "auto" ? detect(systemLanguages()) : pref;
}

export const i18n = $state<{ pref: LangPref; lang: Lang; clock: ClockPref }>({ pref: "auto", lang: "en", clock: "auto" });

function loadClock(): ClockPref {
  try {
    const v = localStorage.getItem(CLOCK_KEY);
    return v === "24" || v === "12" ? v : "auto";
  } catch {
    return "auto";
  }
}

// systemClock is the clock of the system's first language: 24 h for
// fr-FR or en-GB, 12 h for en-US, whatever the interface's language.
export function systemClock(): "24" | "12" {
  try {
    const cycle = new Intl.DateTimeFormat(systemLanguages()[0] || undefined, { hour: "numeric" }).resolvedOptions().hourCycle;
    return cycle === "h11" || cycle === "h12" ? "12" : "24";
  } catch {
    return "24";
  }
}

// hour12 tells whether times are shown with AM/PM.
export function hour12(): boolean {
  return (i18n.clock === "auto" ? systemClock() : i18n.clock) === "12";
}

export function setClock(pref: ClockPref): void {
  i18n.clock = pref;
  try {
    if (pref === "auto") localStorage.removeItem(CLOCK_KEY);
    else localStorage.setItem(CLOCK_KEY, pref);
  } catch {
    // Private browsing: the choice lasts until the page closes.
  }
}

function applyLang() {
  i18n.lang = resolve(i18n.pref);
  if (typeof document !== "undefined") document.documentElement.lang = i18n.lang;
  // For the service worker's notifications (lib/i18n/core).
  if (typeof caches !== "undefined") {
    void caches
      .open(LANG_CACHE)
      .then((c) => c.put(LANG_ENTRY, new Response(i18n.lang)))
      .catch(() => {});
  }
}

// initLanguage reads the choice of this device (before the first paint).
export function initLanguage(): void {
  i18n.pref = loadPref();
  i18n.clock = loadClock();
  applyLang();
  if (typeof window !== "undefined") {
    window.addEventListener("languagechange", () => {
      if (i18n.pref === "auto") applyLang();
    });
  }
}

export function setLanguage(pref: LangPref): void {
  i18n.pref = pref;
  applyLang();
  try {
    if (pref === "auto") localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, pref);
  } catch {
    // Private browsing: the choice lasts until the page closes.
  }
}

// systemLanguage is what "auto" gives on this device.
export function systemLanguage(): Lang {
  return detect(systemLanguages());
}

// t is the text of key in the current language.
export function t(key: Key, params?: Params): string {
  return translate(i18n.lang, key, params);
}

// tParts splits the text of key around the parameter `at`, for a template
// that styles it (<strong>{name}</strong>): [before, after].
export function tParts(key: Key, at: string, params?: Params): [string, string] {
  const mark = "\u0000";
  const [before, after = ""] = t(key, { ...params, [at]: mark }).split(mark);
  return [before, after];
}

// locale is the locale for dates and numbers (Intl).
export function locale(): string {
  if (i18n.lang === "fr") return "fr-FR";
  const own = systemLanguages().find((l) => l.toLowerCase().startsWith("en-"));
  return own ?? "en-US";
}
