// The last known state, kept in IndexedDB so that the app opens without
// network (latest messages of each loaded channel, and the seq to catch up
// from). Cleared at logout.

import type { State } from "./model";

const DB = "heraut";
const STORE = "kv";
const KEY = "snapshot";
// Messages kept per channel: the latest page.
export const KEEP = 50;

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
    await run("readwrite", (st) => st.put({ v: 1, state: trim(s) }, KEY));
  } catch {
    // no IndexedDB (private mode): no offline copy
  }
}

export async function load(): Promise<State | null> {
  try {
    const rec = (await run("readonly", (st) => st.get(KEY))) as { v: number; state: State } | undefined;
    return rec?.v === 1 ? rec.state : null;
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
