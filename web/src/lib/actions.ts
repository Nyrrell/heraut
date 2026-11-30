// The buttons of messages (POST /api/v1/messages/{id}/actions/{index}).

import { dateParts } from "./format";
import { t } from "./i18n.svelte";
import type { MessageAction } from "./types";

// Key of a button in app.actions: "id/index".
export function actionKey(id: number, index: number): string {
  return `${id}/${index}`;
}

// doneLabel: "Fait à 10:32", "Fait hier à 10:32", "Fait le 3 mars à 10:32".
export function doneLabel(ms: number, now: Date = new Date()): string {
  const { days, time, day } = dateParts(ms, now);
  if (days === 0) return t("action.doneAt", { time });
  if (days === 1) return t("action.doneYesterday", { time });
  return t("action.doneOn", { day, time });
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
