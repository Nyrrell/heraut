// Date and color formatting, in the interface's language (lib/i18n).

import { hour12, i18n, locale, t } from "./i18n.svelte";
import { duration as durationIn } from "./i18n/core";

// dateFormat is an Intl formatter for the current locale and clock (kept:
// making one is slow). The clock is the device's choice (Apparence →
// Heure), not the language's.
const formatters = new Map<string, Intl.DateTimeFormat>();
export function dateFormat(options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const loc = locale();
  if (options.hour || options.timeStyle) {
    const h12 = hour12();
    options = { ...options, hourCycle: h12 ? "h12" : "h23" };
    // "2:05 PM", not "02:05 PM".
    if (h12 && options.hour === "2-digit") options.hour = "numeric";
  }
  const key = loc + JSON.stringify(options);
  let f = formatters.get(key);
  if (!f) {
    f = new Intl.DateTimeFormat(loc, options);
    formatters.set(key, f);
  }
  return f;
}

const time = () => dateFormat({ hour: "2-digit", minute: "2-digit" });
const dayMonth = () => dateFormat({ day: "numeric", month: "long" });
const dayMonthYear = () => dateFormat({ day: "numeric", month: "long", year: "numeric" });
const full = () => dateFormat({ dateStyle: "full", timeStyle: "medium" });

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

// dateParts: how many days ago, the time, and the day ("3 mars", with
// the year when it is not this one).
export function dateParts(ms: number, now: Date = new Date()): { days: number; time: string; day: string } {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  const day = d.getFullYear() === now.getFullYear() ? dayMonth().format(d) : dayMonthYear().format(d);
  return { days, time: time().format(d), day };
}

// shortDate: "14:05", "hier à 14:05", "3 mars à 14:05", "3 mars 2025 à 14:05".
export function shortDate(ms: number, now: Date = new Date()): string {
  const { days, time, day } = dateParts(ms, now);
  if (days === 0) return time;
  if (days === 1) return t("date.yesterdayAt", { time });
  return t("date.dayAt", { day, time });
}

// fullDate is shown on hover.
export function fullDate(ms: number): string {
  return full().format(new Date(ms));
}

// dayLabel separates messages of different days: "Aujourd'hui", "Hier", "3 mars 2025".
export function dayLabel(ms: number, now: Date = new Date()): string {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  if (days === 0) return t("date.today");
  if (days === 1) return t("date.yesterday");
  return dayMonthYear().format(d);
}

// dayHeading: a day of a channel, "mardi 2 décembre" (with the year when
// it is not this one), and "today" or "yesterday" for those.
export function dayHeading(ms: number, now: Date = new Date()): { day: string; rel: string } {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  const day = dateFormat(
    d.getFullYear() === now.getFullYear()
      ? { weekday: "long", day: "numeric", month: "long" }
      : { weekday: "long", day: "numeric", month: "long", year: "numeric" },
  ).format(d);
  const rel = days === 0 ? t("date.today") : days === 1 ? t("date.yesterday") : "";
  return { day: day.charAt(0).toUpperCase() + day.slice(1), rel: rel.toLowerCase() };
}

export function sameDay(a: number, b: number): boolean {
  return startOfDay(new Date(a)) === startOfDay(new Date(b));
}

// cssColor turns 0xRRGGBB into "#rrggbb"; null gives the fallback.
export function cssColor(c: number | null | undefined, fallback = "var(--accent)"): string {
  if (c === null || c === undefined || c < 0 || c > 0xffffff) return fallback;
  return "#" + c.toString(16).padStart(6, "0");
}

// Discord timestamp styles (<t:unix:style>).
export type TimeStyle = "t" | "T" | "d" | "D" | "f" | "F" | "R";

const timeStyles: Record<Exclude<TimeStyle, "R">, Intl.DateTimeFormatOptions> = {
  t: { hour: "2-digit", minute: "2-digit" },
  T: { timeStyle: "medium" },
  d: { dateStyle: "short" },
  D: { day: "numeric", month: "long", year: "numeric" },
  f: { dateStyle: "long", timeStyle: "short" },
  F: { dateStyle: "full", timeStyle: "short" },
};

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 365 * 86_400_000],
  ["month", 30 * 86_400_000],
  ["day", 86_400_000],
  ["hour", 3_600_000],
  ["minute", 60_000],
  ["second", 1000],
];

// relativeTime: "il y a 3 heures", "dans 2 jours".
export function relativeTime(ms: number, now: number = Date.now()): string {
  const diff = ms - now;
  for (const [unit, size] of units) {
    if (Math.abs(diff) >= size || unit === "second")
      return new Intl.RelativeTimeFormat(locale(), { numeric: "auto" }).format(Math.round(diff / size), unit);
  }
  return "";
}

// discordTime gives the shown text and the full date for the tooltip.
export function discordTime(ms: number, style: TimeStyle, now: number = Date.now()): { text: string; title: string } {
  const text = style === "R" ? relativeTime(ms, now) : dateFormat(timeStyles[style]).format(new Date(ms));
  return { text, title: fullDate(ms) };
}

// duration writes a length of time briefly, in the interface's language
// (lib/i18n/core).
export function duration(ms: number): string {
  return durationIn(i18n.lang, ms);
}
