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
