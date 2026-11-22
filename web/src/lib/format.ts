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
