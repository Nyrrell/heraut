// The notification mode of a thread, for every device: the menu that sets
// it (message actions, thread panel) and how it is shown.

import type { IconName } from "../components/Icon.svelte";
import type { MenuItem } from "../components/ContextMenu.svelte";
import type { ThreadMode } from "./types";

export type ThreadModeValue = ThreadMode["mode"] | "";

export const THREAD_MODES: { mode: ThreadModeValue; label: string; icon: IconName; hint: string }[] = [
  { mode: "", label: "Défaut", icon: "bell", hint: "Notifications du salon" },
  { mode: "silent", label: "Silencieux", icon: "bellMinus", hint: "Fil silencieux" },
  { mode: "mute", label: "Muet", icon: "bellOff", hint: "Fil muet" },
];

export const threadModeInfo = (mode: ThreadModeValue) => THREAD_MODES.find((t) => t.mode === mode) ?? THREAD_MODES[0];

// The menu's entries, the current one checked.
export function threadModeItems(current: ThreadModeValue, set: (mode: ThreadModeValue) => void): MenuItem[] {
  return THREAD_MODES.map((t) => ({ label: t.label, icon: t.icon, checked: t.mode === current, action: () => set(t.mode) }));
}
