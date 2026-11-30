// The date scroller of a channel (DateRail): its whole history laid out
// along a rail, each day taking a share of the height proportional to its
// number of messages, as the messages do in the channel.

import type { TimelineDay } from "./types";
import { dateFormat } from "./format";

export const PAD = 10; // px kept free at both ends of the rail

export interface Mark {
  y: number;
  text: string;
}
export interface Dot {
  y: number;
  r: number;
}
export interface Layout {
  // Message count before each day.
  cum: number[];
  total: number;
  labels: Mark[];
  dots: Dot[];
}

// localDate reads "YYYY-MM-DD" as a local date (not UTC midnight).
export function localDate(s: string): Date {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(y, m - 1, d);
}

// layout places the labels (months, or days when the history spans less
// than three months) and the dots of the other days, without overlaps.
export function layout(days: TimelineDay[], height: number, now = new Date(), minGap = 18): Layout {
  const cum: number[] = [];
  let total = 0;
  for (const d of days) {
    cum.push(total);
    total += d.count;
  }
  const usable = Math.max(0, height - 2 * PAD);
  const yOf = (i: number) => PAD + (total ? (usable * cum[i]) / total : 0);

  const monthKey = (s: string) => s.slice(0, 7);
  const months = new Set(days.map((d) => monthKey(d.date))).size;
  const byMonth = months >= 3;
  const thisYear = now.getFullYear();

  const labels: Mark[] = [];
  let lastYear = thisYear;
  days.forEach((d, i) => {
    if (byMonth && i > 0 && monthKey(d.date) === monthKey(days[i - 1].date)) return;
    const y = yOf(i);
    if (labels.length && y - labels[labels.length - 1].y < minGap) return;
    const date = localDate(d.date);
    const year = date.getFullYear();
    // The year once it changes, or when it is not this one.
    const withYear = year !== thisYear && (labels.length === 0 || year !== lastYear);
    lastYear = year;
    const text = byMonth
      ? dateFormat({ month: "short", ...(withYear ? { year: "2-digit" } : {}) }).format(date)
      : dateFormat({ day: "numeric", month: "short" }).format(date);
    labels.push({ y, text });
  });

  const max = Math.max(1, ...days.map((d) => d.count));
  const dots: Dot[] = [];
  days.forEach((d, i) => {
    const y = yOf(i) + (total ? (usable * d.count) / total / 2 : 0);
    if (labels.some((l) => Math.abs(l.y - y) < 9)) return;
    if (dots.length && y - dots[dots.length - 1].y < 9) return;
    dots.push({ y, r: 1.5 + 2 * Math.sqrt(d.count / max) });
  });
  return { cum, total, labels, dots };
}

// dayAt is the day under a height of the rail.
export function dayAt(l: Layout, height: number, y: number): number {
  const usable = Math.max(1, height - 2 * PAD);
  const at = ((y - PAD) / usable) * l.total;
  let i = 0;
  while (i + 1 < l.cum.length && l.cum[i + 1] <= at) i++;
  return i;
}

// pointAt is the inverse of yAt: the day under y, and how far into it (0-1).
export function pointAt(l: Layout, height: number, y: number): { day: number; fraction: number } {
  const day = dayAt(l, height, y);
  if (!l.total) return { day, fraction: 0 };
  const usable = Math.max(1, height - 2 * PAD);
  const at = ((y - PAD) / usable) * l.total;
  const count = (l.cum[day + 1] ?? l.total) - l.cum[day];
  return { day, fraction: count ? Math.min(1, Math.max(0, (at - l.cum[day]) / count)) : 0 };
}

// yAt places a point of the history: day i, and a fraction of it (0-1).
export function yAt(l: Layout, height: number, i: number, fraction: number): number {
  if (!l.total) return PAD;
  const usable = Math.max(0, height - 2 * PAD);
  const count = (l.cum[i + 1] ?? l.total) - l.cum[i];
  return PAD + (usable * (l.cum[i] + count * Math.min(1, Math.max(0, fraction)))) / l.total;
}
