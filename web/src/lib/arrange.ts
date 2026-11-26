// Moving a channel or a category in the sidebar: where it lands, and the
// new order that the server is sent.
import type { Group } from "./model";

// move returns ids once id is put at index, counted among ids before the
// move (id may not be in ids yet).
export function move(list: number[], id: number, index: number): number[] {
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

// arrange returns the channels of a category (null: none) once channelId
// is put at index, counted among the category's channels before the move.
export function arrange(groups: Group[], channelId: number, categoryId: number | null, index: number): number[] {
  const g = groups.find((g) => (g.category?.id ?? null) === categoryId);
  return move((g?.channels ?? []).map((c) => c.id), channelId, index);
}

// categoryIds returns the categories in the order shown.
export function categoryIds(groups: Group[]): number[] {
  return groups.flatMap((g) => (g.category ? [g.category.id] : []));
}

// sameOrder tells whether two orders are the same.
export function sameOrder(a: number[], b: number[]): boolean {
  return a.length === b.length && a.every((id, i) => id === b[i]);
}

// unchanged tells whether that order is already the one shown.
export function unchanged(groups: Group[], categoryId: number | null, ids: number[]): boolean {
  const g = groups.find((g) => (g.category?.id ?? null) === categoryId);
  return sameOrder((g?.channels ?? []).map((c) => c.id), ids);
}
