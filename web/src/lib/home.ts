// The home page's wording: rhythms, delays, one-line message summaries.

import type { Message, Problem, Quiet } from "./types";
import { t } from "./i18n.svelte";

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

// rhythmLabel: "chaque jour", "toutes les 6 h", "chaque mois"…
export function rhythmLabel(q: Pick<Quiet, "every_ms" | "every_months">): string {
  const months = q.every_months ?? 0;
  if (months > 0) return months === 1 ? t("rhythm.month") : t("rhythm.months", { n: months });
  const ms = q.every_ms ?? 0;
  if (ms < HOUR * 0.9) return t("rhythm.minutes", { n: Math.max(1, Math.round(ms / 60_000)) });
  // Under 6 h, a share of an hour shows (90m: 1 h 30), rounded to 5 min.
  const min = Math.round(ms / 300_000) * 5;
  if (ms < 6 * HOUR && min % 60 >= 10 && min % 60 <= 50)
    return t("rhythm.hoursMinutes", { h: Math.floor(min / 60), m: String(min % 60).padStart(2, "0") });
  if (ms < 1.5 * HOUR) return t("rhythm.hour");
  if (ms < 0.9 * DAY) return t("rhythm.hours", { n: Math.round(ms / HOUR) });
  if (ms < 1.5 * DAY) return t("rhythm.day");
  const days = Math.round(ms / DAY);
  if (days === 7) return t("rhythm.week");
  if (days % 7 === 0) return t("rhythm.weeks", { n: days / 7 });
  return t("rhythm.days", { n: days });
}

// since: "9 h", "3 j", "45 j" ("3 d" in English).
export function since(ms: number, now = Date.now()): string {
  const d = Math.max(0, now - ms);
  if (d < HOUR) return t("unit.minutes", { n: Math.max(1, Math.round(d / 60_000)) });
  if (d < 2 * DAY) return t("unit.hours", { n: Math.round(d / HOUR) });
  return t("unit.days", { n: Math.round(d / DAY) });
}

// quietText: "rien depuis 3 j · d'habitude chaque jour" (or "attendu
// chaque jour" when declared; "jamais reçu" before any message).
export function quietText(q: Quiet, now = Date.now()): string {
  if (q.never) return t("quiet.never", { rhythm: rhythmLabel(q) });
  return t(q.declared ? "quiet.expected" : "quiet.usual", { since: since(q.last_at, now), rhythm: rhythmLabel(q) });
}

// summary is a message in one line: its title, else the first line of its
// text, else its first embed's title, else its sender.
export function summary(m: Message): string {
  const first = (m.content ?? "")
    .split("\n")
    .map((l) => l.replace(/[*_`>#~|]+/g, "").trim())
    .find(Boolean);
  return m.title || first || m.embeds?.[0]?.title || m.author_name || t("summary.noText");
}

// severity of a problem, for its dot and label.
export function severity(p: Problem): { level: "danger" | "warn"; label: string } {
  const m = p.message;
  if (m.priority === "urgent") return { level: "danger", label: t("severity.urgent") };
  if (m.tone === "error") return { level: "danger", label: t("severity.error") };
  return { level: "warn", label: t("severity.warning") };
}

// parseEvery reads a declared interval ("90m", "1d", "2w", "1mo"), as the
// server does; null if it is not one.
export function parseEvery(s: string): Pick<Quiet, "every_ms" | "every_months"> | null {
  const m = /^\s*([1-9][0-9]{0,4})(mo|m|h|d|w)\s*$/.exec(s);
  if (!m) return null;
  const n = Number(m[1]);
  if (m[2] === "mo") return { every_months: n };
  const unit = { m: 60_000, h: HOUR, d: DAY, w: 7 * DAY }[m[2] as "m" | "h" | "d" | "w"];
  return { every_ms: n * unit };
}

// declaredLabel: "chaque mois", "toutes les 6 h" (as written if unknown).
export function declaredLabel(every: string): string {
  const e = parseEvery(every);
  return e ? rhythmLabel(e) : every;
}

// graceLabel: "90 min", "6 h", "2 j", "1 sem.".
export function graceLabel(grace: string): string {
  const m = /^\s*([0-9]+)(m|h|d|w)\s*$/.exec(grace);
  if (!m) return grace;
  const key = ({ m: "unit.minutes", h: "unit.hours", d: "unit.days", w: "unit.weeks" } as const)[m[2] as "m" | "h" | "d" | "w"];
  return t(key, { n: m[1] });
}
