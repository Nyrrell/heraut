// The home page's wording: rhythms, delays, one-line message summaries.

import type { Message, Problem, Quiet } from "./types";

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

// rhythmLabel: "chaque jour", "toutes les 6 h", "chaque mois"…
export function rhythmLabel(q: Pick<Quiet, "every_ms" | "every_months">): string {
  const months = q.every_months ?? 0;
  if (months > 0) return months === 1 ? "chaque mois" : `tous les ${months} mois`;
  const ms = q.every_ms ?? 0;
  if (ms < HOUR * 0.9) return `toutes les ${Math.max(1, Math.round(ms / 60_000))} min`;
  // Under 6 h, a share of an hour shows (90m: 1 h 30), rounded to 5 min.
  const min = Math.round(ms / 300_000) * 5;
  if (ms < 6 * HOUR && min % 60 >= 10 && min % 60 <= 50)
    return `toutes les ${Math.floor(min / 60)} h ${String(min % 60).padStart(2, "0")}`;
  if (ms < 1.5 * HOUR) return "toutes les heures";
  if (ms < 0.9 * DAY) return `toutes les ${Math.round(ms / HOUR)} h`;
  if (ms < 1.5 * DAY) return "chaque jour";
  const days = Math.round(ms / DAY);
  if (days === 7) return "chaque semaine";
  if (days % 7 === 0) return `toutes les ${days / 7} semaines`;
  return `tous les ${days} jours`;
}

// since: "9 h", "3 j", "45 j".
export function since(ms: number, now = Date.now()): string {
  const d = Math.max(0, now - ms);
  if (d < HOUR) return `${Math.max(1, Math.round(d / 60_000))} min`;
  if (d < 2 * DAY) return `${Math.round(d / HOUR)} h`;
  return `${Math.round(d / DAY)} j`;
}

// quietText: "rien depuis 3 j · d'habitude chaque jour" (or "attendu
// chaque jour" when declared; "jamais reçu" before any message).
export function quietText(q: Quiet, now = Date.now()): string {
  if (q.never) return `jamais reçu · attendu ${rhythmLabel(q)}`;
  return `rien depuis ${since(q.last_at, now)} · ${q.declared ? "attendu" : "d'habitude"} ${rhythmLabel(q)}`;
}

// summary is a message in one line: its title, else the first line of its
// text, else its first embed's title, else its sender.
export function summary(m: Message): string {
  const first = (m.content ?? "")
    .split("\n")
    .map((l) => l.replace(/[*_`>#~|]+/g, "").trim())
    .find(Boolean);
  return m.title || first || m.embeds?.[0]?.title || m.author_name || "(sans texte)";
}

// severity of a problem, for its dot and label.
export function severity(p: Problem): { level: "danger" | "warn"; label: string } {
  const m = p.message;
  if (m.priority === "urgent") return { level: "danger", label: "urgent" };
  if (m.tone === "error") return { level: "danger", label: "erreur" };
  return { level: "warn", label: "avertissement" };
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
  return `${m[1]} ${{ m: "min", h: "h", d: "j", w: "sem." }[m[2] as "m" | "h" | "d" | "w"]}`;
}
