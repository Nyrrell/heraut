// The buttons of messages (POST /api/v1/messages/{id}/actions/{index}).

import { shortDate } from "./format";
import type { MessageAction } from "./types";

// Key of a button in app.actions: "id/index".
export function actionKey(id: number, index: number): string {
  return `${id}/${index}`;
}

// doneLabel: "Fait à 10:32", "Fait hier à 10:32", "Fait le 3 mars à 10:32".
export function doneLabel(ms: number, now: Date = new Date()): string {
  const d = shortDate(ms, now);
  if (/^\d/.test(d)) return (d.includes(" à ") ? "Fait le " : "Fait à ") + d;
  return "Fait " + d;
}

// What the button shows besides its label.
export type ActionState = "idle" | "confirm" | "running" | "done" | "failed";

export function actionState(a: MessageAction, running: boolean, confirming: boolean): ActionState {
  if (a.done_at) return "done";
  if (running) return "running";
  if (confirming) return "confirm";
  if (a.error) return "failed";
  return "idle";
}
