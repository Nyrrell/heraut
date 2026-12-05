// The look of the interface, chosen per device (Réglages → Apparence) and
// kept in this browser: the theme, how tinted messages stand apart, the
// density of the messages, the text size and the colours of the tones.

export type Theme = "auto" | "dark" | "light";
export type Tinted = "flush" | "spaced" | "cards";
export type Density = "compact" | "normal" | "airy";
export type TextSize = "small" | "normal" | "large";
export type ToneName = "success" | "info" | "warning" | "error";

export interface Appearance {
  // auto follows the system (prefers-color-scheme).
  theme: Theme;
  tinted: Tinted;
  density: Density;
  text: TextSize;
  // #rrggbb; a missing tone keeps the theme's colour.
  tones: Partial<Record<ToneName, string>>;
}

export const DEFAULT_APPEARANCE: Appearance = { theme: "auto", tinted: "spaced", density: "normal", text: "normal", tones: {} };

// The CSS variable of each tone (app.css), and its default colour. Only
// what shows a tone uses them: the rest of the interface keeps its colours.
export const TONE_VARS: Record<ToneName, { variable: string; color: string }> = {
  success: { variable: "--tone-success", color: "#62d394" },
  info: { variable: "--tone-info", color: "#8fb3ff" },
  warning: { variable: "--tone-warning", color: "#f2c45a" },
  error: { variable: "--tone-error", color: "#ff9aa0" },
};

const TEXT_SCALE: Record<TextSize, string> = { small: "93.75%", normal: "100%", large: "112.5%" };
const DENSITY: Record<Density, string> = { compact: "0.55", normal: "1", airy: "1.5" };
const HEX = /^#[0-9a-f]{6}$/;

function pick<T extends string>(v: unknown, allowed: readonly T[], fallback: T): T {
  return allowed.includes(v as T) ? (v as T) : fallback;
}

// normalize reads a stored value, dropping what it does not know.
export function normalize(raw: unknown): Appearance {
  const o = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
  const tones: Partial<Record<ToneName, string>> = {};
  const t = (o.tones && typeof o.tones === "object" ? o.tones : {}) as Record<string, unknown>;
  for (const name of Object.keys(TONE_VARS) as ToneName[]) {
    const c = typeof t[name] === "string" ? (t[name] as string).toLowerCase() : "";
    if (HEX.test(c)) tones[name] = c;
  }
  return {
    theme: pick(o.theme, ["auto", "dark", "light"], DEFAULT_APPEARANCE.theme),
    tinted: pick(o.tinted, ["flush", "spaced", "cards"], DEFAULT_APPEARANCE.tinted),
    density: pick(o.density, ["compact", "normal", "airy"], DEFAULT_APPEARANCE.density),
    text: pick(o.text, ["small", "normal", "large"], DEFAULT_APPEARANCE.text),
    tones,
  };
}

// cssFor is what apply sets on the root element.
export function cssFor(a: Appearance): { data: Record<string, string>; vars: Record<string, string> } {
  const vars: Record<string, string> = { "--text-scale": TEXT_SCALE[a.text], "--density": DENSITY[a.density] };
  for (const [name, c] of Object.entries(a.tones)) vars[TONE_VARS[name as ToneName].variable] = c;
  return { data: { theme: a.theme, tinted: a.tinted }, vars };
}

const KEY = "heraut.appearance";

export function load(): Appearance {
  try {
    return normalize(JSON.parse(localStorage.getItem(KEY) ?? "null"));
  } catch {
    return { ...DEFAULT_APPEARANCE, tones: {} };
  }
}

export function save(a: Appearance): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(a));
  } catch {
    // Private browsing: the choice lasts until the page closes.
  }
}

// The colour of the browser's bars (meta theme-color), per theme: the
// sidebar's background.
const BAR_COLOR = { dark: "#0b101b", light: "#edf1f6" } as const;

// systemTheme is the theme the system asks for (what auto follows).
export function systemTheme(): "dark" | "light" {
  return typeof matchMedia === "function" && matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
}

export function apply(a: Appearance, root: HTMLElement = document.documentElement): void {
  const { data, vars } = cssFor(a);
  for (const [k, v] of Object.entries(data)) root.dataset[k] = v;
  for (const { variable } of Object.values(TONE_VARS)) root.style.removeProperty(variable);
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, v);
  // The Android app colours its system bars to match.
  window.HerautApp?.setTheme?.(a.theme);
  // Each meta keeps its media query; a forced theme gives them all its colour.
  for (const meta of root.ownerDocument.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    const own = (meta.getAttribute("media") ?? "").includes("light") ? "light" : "dark";
    meta.content = BAR_COLOR[a.theme === "auto" ? own : a.theme];
  }
}
