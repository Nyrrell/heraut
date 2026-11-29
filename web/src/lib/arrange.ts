// Moving channels and categories in the sidebar: the orders sent to the
// server.

import type { Group } from "./model";

// move returns list with id put at index (counted before the move).
export function move<T>(list: T[], id: T, index: number): T[] {
  const ids = [...list];
  const from = ids.indexOf(id);
  let at = index;
  if (from >= 0) {
    ids.splice(from, 1);
    if (from < index) at--;
  }
  ids.splice(Math.max(0, Math.min(at, ids.length)), 0, id);
  return ids;
}

// arrange returns the channels of a category once channelId is put at
// index, counted among the category's channels before the move.
export function arrange(groups: Group[], channelId: number, categoryId: number, index: number): number[] {
  const g = groups.find((g) => g.category?.id === categoryId);
  return move((g?.channels ?? []).map((c) => c.id), channelId, index);
}

// sameOrder tells whether two orders are the same.
export function sameOrder<T>(a: T[], b: T[]): boolean {
  return a.length === b.length && a.every((id, i) => id === b[i]);
}

// unchanged tells whether that order is already the one of the category.
export function unchanged(groups: Group[], categoryId: number, ids: number[]): boolean {
  const g = groups.find((g) => g.category?.id === categoryId);
  return sameOrder((g?.channels ?? []).map((c) => c.id), ids);
}

// One row of the top level: a category (with its channels), or a channel
// without a category.
export type Placement = { category: number } | { channel: number };

// A key per top-level row: categories and channels have separate ids.
export function placementKey(p: Placement): string {
  return "category" in p ? `cat-${p.category}` : `ch-${p.channel}`;
}

// topLevel returns the top level in the order shown.
export function topLevel(groups: Group[]): Placement[] {
  return groups.flatMap((g): Placement[] =>
    g.category ? [{ category: g.category.id }] : g.channels.map((c) => ({ channel: c.id })),
  );
}

// placeTop returns the top level once item is put at index (counted before
// the move); a channel from a category joins it.
export function placeTop(groups: Group[], item: Placement, index: number): Placement[] {
  const top = topLevel(groups);
  const keys = move(top.map(placementKey), placementKey(item), index);
  const byKey = new Map<string, Placement>([...top, item].map((p) => [placementKey(p), p]));
  return keys.map((k) => byKey.get(k)!);
}

// topUnchanged tells whether that top level is already the one shown.
export function topUnchanged(groups: Group[], items: Placement[]): boolean {
  return sameOrder(topLevel(groups).map(placementKey), items.map(placementKey));
}
