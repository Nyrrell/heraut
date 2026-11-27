// The look of the interface, chosen per device (Réglages → Apparence) and
// kept in this browser: how tinted messages stand apart, the density of
// the messages, the text size and the colours of the tones.

export type Tinted = "flush" | "spaced" | "cards";
export type Density = "compact" | "normal" | "airy";
export type TextSize = "small" | "normal" | "large";
export type ToneName = "success" | "info" | "warning" | "error";

export interface Appearance {
  tinted: Tinted;
  density: Density;
  text: TextSize;
  // #rrggbb; a missing tone keeps the theme's colour.
  tones: Partial<Record<ToneName, string>>;
}

export const DEFAULT_APPEARANCE: Appearance = { tinted: "spaced", density: "normal", text: "normal", tones: {} };

// The CSS variable of each tone (app.css), and its default colour. Only
// what shows a tone uses them: the rest of the interface keeps its colours.
export const TONE_VARS: Record<ToneName, { variable: string; color: string; label: string }> = {
  success: { variable: "--tone-success", color: "#23a55a", label: "Succès" },
  info: { variable: "--tone-info", color: "#3b9cf6", label: "Info" },
  warning: { variable: "--tone-warning", color: "#f0b232", label: "Avertissement" },
  error: { variable: "--tone-error", color: "#f23f43", label: "Erreur et urgent" },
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
  return { data: { tinted: a.tinted }, vars };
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

export function apply(a: Appearance, root: HTMLElement = document.documentElement): void {
  const { data, vars } = cssFor(a);
  for (const [k, v] of Object.entries(data)) root.dataset[k] = v;
  for (const { variable } of Object.values(TONE_VARS)) root.style.removeProperty(variable);
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, v);
}
