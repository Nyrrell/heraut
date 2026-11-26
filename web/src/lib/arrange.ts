// Moving a channel in the sidebar: where it lands, and the new order of
// its category that the server is sent.
import type { Group } from "./model";

// arrange returns the channels of a category (null: none) once channelId
// is put at index, counted among the category's channels before the move.
export function arrange(groups: Group[], channelId: number, categoryId: number | null, index: number): number[] {
  const g = groups.find((g) => (g.category?.id ?? null) === categoryId);
  const ids = (g?.channels ?? []).map((c) => c.id);
  const from = ids.indexOf(channelId);
  let at = index;
  if (from >= 0) {
    ids.splice(from, 1);
    if (from < index) at--;
  }
  ids.splice(Math.max(0, Math.min(at, ids.length)), 0, channelId);
  return ids;
}

// unchanged tells whether that order is already the one shown.
export function unchanged(groups: Group[], categoryId: number | null, ids: number[]): boolean {
  const g = groups.find((g) => (g.category?.id ?? null) === categoryId);
  const now = (g?.channels ?? []).map((c) => c.id);
  return now.length === ids.length && now.every((id, i) => id === ids[i]);
}
