// The last known state, kept in IndexedDB so that the app opens without
// network (latest messages of each loaded channel, and the seq to catch up
// from). Cleared at logout, and no longer shown MAX_AGE after it was saved:
// a device revoked while it cannot reach the server (lost, stolen) does not
// keep showing the messages for good.

import type { State } from "./model";

const DB = "heraut";
const STORE = "kv";
const KEY = "snapshot";
// Messages kept per channel: the latest page.
export const KEEP = 50;
// How long a copy may be shown without the server answering.
export const MAX_AGE = 7 * 24 * 3600 * 1000;

type Record = { v: number; at?: number; state: State };

// usable is the state of a saved record still fit to show at now.
export function usable(rec: Record | undefined, now: number): State | null {
  if (rec?.v !== 1 || rec.at === undefined || now - rec.at > MAX_AGE || rec.at > now + 60_000) return null;
  return rec.state;
}

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE);
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function run<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await open();
  try {
    return await new Promise<T>((resolve, reject) => {
      const req = fn(db.transaction(STORE, mode).objectStore(STORE));
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error);
    });
  } finally {
    db.close();
  }
}

// trim keeps the latest messages of each channel. Older ones are fetched
// again when scrolling up ("more" is then true).
export function trim(s: State): State {
  const messages: State["messages"] = {};
  for (const [id, cm] of Object.entries(s.messages)) {
    const cut = cm.messages.length > KEEP;
    messages[Number(id)] = { messages: cut ? cm.messages.slice(-KEEP) : cm.messages, more: cm.more || cut };
  }
  return { ...s, messages };
}

export async function save(s: State): Promise<void> {
  try {
    const rec: Record = { v: 1, at: Date.now(), state: trim(s) };
    await run("readwrite", (st) => st.put(rec, KEY));
  } catch {
    // no IndexedDB (private mode): no offline copy
  }
}

export async function load(): Promise<State | null> {
  try {
    const rec = (await run("readonly", (st) => st.get(KEY))) as Record | undefined;
    const state = usable(rec, Date.now());
    if (rec && !state) await clear(); // too old: gone for good
    return state;
  } catch {
    return null;
  }
}

export async function clear(): Promise<void> {
  try {
    await run("readwrite", (st) => st.delete(KEY));
  } catch {
    // nothing to clear
  }
}
