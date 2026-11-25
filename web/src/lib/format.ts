// Date and color formatting, in French.

const time = new Intl.DateTimeFormat("fr-FR", { hour: "2-digit", minute: "2-digit" });
const dayMonth = new Intl.DateTimeFormat("fr-FR", { day: "numeric", month: "long" });
const dayMonthYear = new Intl.DateTimeFormat("fr-FR", { day: "numeric", month: "long", year: "numeric" });
const full = new Intl.DateTimeFormat("fr-FR", { dateStyle: "full", timeStyle: "medium" });

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

// shortDate: "14:05", "hier à 14:05", "3 mars à 14:05", "3 mars 2025 à 14:05".
export function shortDate(ms: number, now: Date = new Date()): string {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  if (days === 0) return time.format(d);
  if (days === 1) return "hier à " + time.format(d);
  const day = d.getFullYear() === now.getFullYear() ? dayMonth.format(d) : dayMonthYear.format(d);
  return day + " à " + time.format(d);
}

// fullDate is shown on hover.
export function fullDate(ms: number): string {
  return full.format(new Date(ms));
}

// dayLabel separates messages of different days: "Aujourd'hui", "Hier", "3 mars 2025".
export function dayLabel(ms: number, now: Date = new Date()): string {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  if (days === 0) return "Aujourd'hui";
  if (days === 1) return "Hier";
  return dayMonthYear.format(d);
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

const timeStyles: Record<Exclude<TimeStyle, "R">, Intl.DateTimeFormat> = {
  t: time,
  T: new Intl.DateTimeFormat("fr-FR", { timeStyle: "medium" }),
  d: new Intl.DateTimeFormat("fr-FR", { dateStyle: "short" }),
  D: dayMonthYear,
  f: new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeStyle: "short" }),
  F: new Intl.DateTimeFormat("fr-FR", { dateStyle: "full", timeStyle: "short" }),
};

const relative = new Intl.RelativeTimeFormat("fr-FR", { numeric: "auto" });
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
    if (Math.abs(diff) >= size || unit === "second") return relative.format(Math.round(diff / size), unit);
  }
  return "";
}

// discordTime gives the shown text and the full date for the tooltip.
export function discordTime(ms: number, style: TimeStyle, now: number = Date.now()): { text: string; title: string } {
  const text = style === "R" ? relativeTime(ms, now) : timeStyles[style].format(new Date(ms));
  return { text, title: fullDate(ms) };
}

// duration writes a length of time briefly: "moins d'une minute",
// "12 min", "2 h 05", "3 j 4 h".
export function duration(ms: number): string {
  const min = Math.floor(ms / 60_000);
  if (min < 1) return "moins d'une minute";
  if (min < 60) return `${min} min`;
  const h = Math.floor(min / 60);
  if (h < 24) return `${h} h ${String(min % 60).padStart(2, "0")}`;
  const d = Math.floor(h / 24);
  return h % 24 ? `${d} j ${h % 24} h` : `${d} j`;
}
