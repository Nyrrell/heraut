// Helpers for Embed.svelte: safe URLs and the field grid.

import type { EmbedField } from "./types";

// safeUrl keeps http(s) URLs only. The server already checks them; this
// guards the href and src attributes that Svelte sets as given.
export function safeUrl(u: string | null | undefined): string | undefined {
  if (!u) return undefined;
  try {
    const url = new URL(u);
    return url.protocol === "https:" || url.protocol === "http:" ? url.href : undefined;
  } catch {
    return undefined;
  }
}

// localImage keeps images served by heraut itself (its copies under
// /api/v1/blobs/, or its own files). Remote images, in messages older than
// the image cache, are not loaded: the CSP would block them anyway.
export function localImage(u: string | null | undefined, origin: string = location.origin): string | undefined {
  if (!u) return undefined;
  try {
    const url = new URL(u, origin);
    return url.origin === origin && (url.protocol === "https:" || url.protocol === "http:") ? url.href : undefined;
  } catch {
    return undefined;
  }
}

// fieldRows groups fields as Discord does: a run of inline fields shares
// a row, up to 3 per row (2 next to a thumbnail); other fields take a row.
export function fieldRows(fields: EmbedField[], hasThumbnail: boolean): EmbedField[][] {
  const max = hasThumbnail ? 2 : 3;
  const rows: EmbedField[][] = [];
  let row: EmbedField[] = [];
  for (const f of fields) {
    if (f.inline && row.length < max) {
      row.push(f);
      continue;
    }
    if (row.length) rows.push(row);
    row = f.inline ? [f] : [];
    if (!f.inline) rows.push([f]);
  }
  if (row.length) rows.push(row);
  return rows;
}

// embedTimestamp parses the ISO time of an embed; invalid gives null.
export function embedTimestamp(iso: string | undefined): number | null {
  if (!iso) return null;
  const ms = Date.parse(iso);
  return Number.isNaN(ms) ? null : ms;
}
