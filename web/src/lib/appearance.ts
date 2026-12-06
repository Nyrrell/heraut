// The look of the interface, chosen per device (Réglages → Apparence) and
// kept in this browser: the theme, the accent, the density of the messages, the text size and the colours of the tones.

export type Theme = "auto" | "dark" | "light";
export type Density = "compact" | "normal" | "airy";
export type TextSize = "small" | "normal" | "large";
export type ToneName = "success" | "info" | "warning" | "error";
export type AccentName = "neutral" | "emerald" | "indigo" | "violet" | "fuchsia";

export interface Appearance {
  // auto follows the system (prefers-color-scheme).
  theme: Theme;
  // Links, filled buttons, focus and selection; each one has a shade for
  // each theme.
  accent: AccentName;
  density: Density;
  text: TextSize;
  // #rrggbb, for the dark theme (tones) and the light one (tonesLight); a
  // missing tone keeps the theme's colour.
  tones: Partial<Record<ToneName, string>>;
  tonesLight: Partial<Record<ToneName, string>>;
}

export const DEFAULT_APPEARANCE: Appearance = { theme: "auto", accent: "neutral", density: "normal", text: "normal", tones: {}, tonesLight: {} };

// The accents: a light shade for the dark theme (dark), a deep one for the
// light theme (light), and the text on each (a filled button). Away from
// the tones' hues; each one reads on its theme's background (tested).
export const ACCENTS: Record<AccentName, { dark: string; light: string; textDark: string; textLight: string }> = {
  neutral: { dark: "#e6ebf2", light: "#1b2a44", textDark: "#0f1522", textLight: "#ffffff" },
  emerald: { dark: "#3ccfae", light: "#00755e", textDark: "#0f1522", textLight: "#ffffff" },
  indigo: { dark: "#a9a6ff", light: "#4b45c6", textDark: "#0f1522", textLight: "#ffffff" },
  violet: { dark: "#d09cff", light: "#7b3cc4", textDark: "#0f1522", textLight: "#ffffff" },
  fuchsia: { dark: "#f58ee0", light: "#a3238c", textDark: "#0f1522", textLight: "#ffffff" },
};

// The CSS variable of each tone (app.css), and its default colour in the
// dark theme (color) and the light one (light). Only what shows a tone
// uses them: the rest of the interface keeps its colours.
export const TONE_VARS: Record<ToneName, { variable: string; color: string; light: string }> = {
  success: { variable: "--tone-success", color: "#62d394", light: "#1d7f47" },
  info: { variable: "--tone-info", color: "#8fb3ff", light: "#2d5bc4" },
  warning: { variable: "--tone-warning", color: "#f2c45a", light: "#8a5d00" },
  error: { variable: "--tone-error", color: "#ff9aa0", light: "#b42a35" },
};

// The background a tone's text sits on, per theme (--bg): its contrast.
export const THEME_BG = { dark: "#0f1522", light: "#f6f8fb" } as const;

// contrast is the WCAG ratio of two #rrggbb colours.
export function contrast(a: string, b: string): number {
  const lum = (hex: string) => {
    const v = parseInt(hex.slice(1), 16);
    const [r, g, bl] = [v >> 16, (v >> 8) & 255, v & 255].map((c) => {
      const x = c / 255;
      return x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

const TEXT_SCALE: Record<TextSize, string> = { small: "93.75%", normal: "100%", large: "112.5%" };
const DENSITY: Record<Density, string> = { compact: "0.55", normal: "1", airy: "1.5" };
const HEX = /^#[0-9a-f]{6}$/;

function pick<T extends string>(v: unknown, allowed: readonly T[], fallback: T): T {
  return allowed.includes(v as T) ? (v as T) : fallback;
}

// normalize reads a stored value, dropping what it does not know.
export function normalize(raw: unknown): Appearance {
  const o = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
  const read = (v: unknown) => {
    const tones: Partial<Record<ToneName, string>> = {};
    const t = (v && typeof v === "object" ? v : {}) as Record<string, unknown>;
    for (const name of Object.keys(TONE_VARS) as ToneName[]) {
      const c = typeof t[name] === "string" ? (t[name] as string).toLowerCase() : "";
      if (HEX.test(c)) tones[name] = c;
    }
    return tones;
  };
  // Before tonesLight, a colour was the same in both themes: it stays the
  // dark theme's.
  const tones = read(o.tones);
  const tonesLight = read(o.tonesLight);
  return {
    theme: pick(o.theme, ["auto", "dark", "light"], DEFAULT_APPEARANCE.theme),
    accent: pick(o.accent, Object.keys(ACCENTS) as AccentName[], DEFAULT_APPEARANCE.accent),
    density: pick(o.density, ["compact", "normal", "airy"], DEFAULT_APPEARANCE.density),
    text: pick(o.text, ["small", "normal", "large"], DEFAULT_APPEARANCE.text),
    tones,
    tonesLight,
  };
}

// cssFor is what apply sets on the root element.
export function cssFor(a: Appearance): { data: Record<string, string>; vars: Record<string, string> } {
  const vars: Record<string, string> = { "--text-scale": TEXT_SCALE[a.text], "--density": DENSITY[a.density] };
  for (const [name, v] of Object.entries(TONE_VARS) as [ToneName, (typeof TONE_VARS)[ToneName]][]) {
    const dark = a.tones[name];
    const light = a.tonesLight[name];
    if (dark || light) vars[v.variable] = `light-dark(${light ?? v.light}, ${dark ?? v.color})`;
  }
  if (a.accent !== "neutral") {
    const c = ACCENTS[a.accent];
    vars["--accent"] = `light-dark(${c.light}, ${c.dark})`;
    vars["--accent-text"] = `light-dark(${c.textLight}, ${c.textDark})`;
  }
  return { data: { theme: a.theme }, vars };
}

const KEY = "heraut.appearance";

export function load(): Appearance {
  try {
    return normalize(JSON.parse(localStorage.getItem(KEY) ?? "null"));
  } catch {
    return { ...DEFAULT_APPEARANCE, tones: {}, tonesLight: {} };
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
  root.style.removeProperty("--accent");
  root.style.removeProperty("--accent-text");
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, v);
  // The Android app colours its system bars to match.
  window.HerautApp?.setTheme?.(a.theme);
  // Each meta keeps its media query; a forced theme gives them all its colour.
  for (const meta of root.ownerDocument.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    const own = (meta.getAttribute("media") ?? "").includes("light") ? "light" : "dark";
    meta.content = BAR_COLOR[a.theme === "auto" ? own : a.theme];
  }
}
