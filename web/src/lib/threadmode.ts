// The notification mode of a thread, for every device: the menu that sets
// it (message actions, thread panel) and how it is shown.

import type { IconName } from "../components/Icon.svelte";
import type { MenuItem } from "../components/ContextMenu.svelte";
import type { ThreadMode } from "./types";
import { t, type Key } from "./i18n.svelte";

export type ThreadModeValue = ThreadMode["mode"] | "";

const MODES: { mode: ThreadModeValue; label: Key; icon: IconName; hint: Key }[] = [
  { mode: "", label: "threadMode.default", icon: "bell", hint: "threadMode.default.hint" },
  { mode: "silent", label: "threadMode.silent", icon: "bellMinus", hint: "threadMode.silent.hint" },
  { mode: "mute", label: "threadMode.mute", icon: "bellOff", hint: "threadMode.mute.hint" },
];

// threadModeInfo: the mode's icon and texts, in the interface's language.
export function threadModeInfo(mode: ThreadModeValue): { mode: ThreadModeValue; label: string; icon: IconName; hint: string } {
  const m = MODES.find((x) => x.mode === mode) ?? MODES[0];
  return { mode: m.mode, label: t(m.label), icon: m.icon, hint: t(m.hint) };
}

// The menu's entries, the current one checked.
export function threadModeItems(current: ThreadModeValue, set: (mode: ThreadModeValue) => void): MenuItem[] {
  return MODES.map((m) => ({ label: t(m.label), icon: m.icon, checked: m.mode === current, action: () => set(m.mode) }));
}
