// The search panel's pure parts (Search.svelte), kept apart to be tested.

import type { Priority, SearchParams, Tone } from "./types";
import type { Key } from "./i18n.svelte";

export type Period = "any" | "day" | "week" | "month" | "custom";

// The labels are translation keys (lib/i18n).
export const PERIODS: { value: Period; label: Key }[] = [
  { value: "any", label: "search.period.any" },
  { value: "day", label: "search.period.day" },
  { value: "week", label: "search.period.week" },
  { value: "month", label: "search.period.month" },
  { value: "custom", label: "search.period.custom" },
];

export const TONE_FILTERS: { value: Tone | "none"; label: Key }[] = [
  { value: "error", label: "tone.error" },
  { value: "warning", label: "tone.warning" },
  { value: "success", label: "tone.success" },
  { value: "info", label: "tone.info" },
  { value: "none", label: "tone.none" },
];

export const PRIORITY_FILTERS: { value: Priority; label: Key }[] = [
  { value: "urgent", label: "common.urgent" },
  { value: "normal", label: "priority.normal" },
  { value: "silent", label: "message.silent" },
];

export interface SearchForm {
  text: string;
  channel: number | null; // null: every channel
  tones: (Tone | "none")[];
  priorities: Priority[];
  sender: string;
  period: Period;
  from: string; // yyyy-mm-dd, custom period
  to: string; // yyyy-mm-dd, included
}

export function emptyForm(): SearchForm {
  return { text: "", channel: null, tones: [], priorities: [], sender: "", period: "any", from: "", to: "" };
}

const DAY = 24 * 3600 * 1000;

// localDay is the start of a yyyy-mm-dd day in local time.
function localDay(s: string): number | undefined {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  return m ? new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])).getTime() : undefined;
}

// toParams turns the form into the API's parameters; null when there is
// nothing to search yet.
export function toParams(f: SearchForm, now: number = Date.now()): SearchParams | null {
  const p: SearchParams = {};
  if (f.text.trim()) p.q = f.text.trim();
  if (f.channel) p.channel = f.channel;
  if (f.tones.length) p.tone = f.tones;
  if (f.priorities.length) p.priority = f.priorities;
  if (f.sender.trim()) p.sender = f.sender.trim();
  switch (f.period) {
    case "day":
      p.since = now - DAY;
      break;
    case "week":
      p.since = now - 7 * DAY;
      break;
    case "month":
      p.since = now - 30 * DAY;
      break;
    case "custom": {
      const from = localDay(f.from);
      const to = localDay(f.to);
      if (from !== undefined) p.since = from;
      if (to !== undefined) p.until = to + DAY; // the last day included
      break;
    }
  }
  return Object.keys(p).length > 0 ? p : null;
}

// filterCount is how many filters are set, for the "Filtres" button.
export function filterCount(f: SearchForm): number {
  return f.tones.length + f.priorities.length + (f.sender.trim() ? 1 : 0) + (f.period !== "any" ? 1 : 0);
}

// snippetParts splits a snippet on its markers (\x02 ... \x03) into plain
// and matched parts, to be shown as text (never as HTML).
export function snippetParts(s: string): { text: string; hit: boolean }[] {
  const out: { text: string; hit: boolean }[] = [];
  for (const [i, part] of s.split("\x02").entries()) {
    if (i === 0) {
      if (part) out.push({ text: part, hit: false });
      continue;
    }
    const [hit, rest = ""] = part.split("\x03");
    if (hit) out.push({ text: hit, hit: true });
    if (rest) out.push({ text: rest, hit: false });
  }
  return out;
}

// stripMarkdown removes the Markdown marks of an excerpt shown as text
// (bold, italics, code, strikethrough, spoilers, heading and quote marks).
export function stripMarkdown(s: string): string {
  return s
    .replace(/(\*\*|__|~~|\|\||`)/g, "")
    .replace(/(^|\s)[*_](\S)/g, "$1$2")
    .replace(/(\S)[*_](?=\s|$)/g, "$1")
    .replace(/^\s*(#{1,3}|>|-#)\s+/gm, "");
}
