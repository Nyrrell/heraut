<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import Icon, { type IconName } from "./Icon.svelte";
  // A destructive action that asks once. The first click arms it: it
  // turns into "Confirmer", in place and at the same width (nothing
  // moves); the second click does it. A click anywhere else, or Escape,
  // takes it back. The parent holds the state (armed) and shows what the
  // action does below its row, with ConfirmText.
  let {
    label,
    confirmLabel = t("common.confirm"),
    armed,
    onarm,
    ondisarm,
    onconfirm,
    small = true,
    warn = false,
    keep = null,
    icon,
  }: {
    label: string;
    confirmLabel?: string;
    armed: boolean;
    onarm: () => void;
    ondisarm: () => void;
    onconfirm: () => void;
    small?: boolean;
    // Orange instead of red: it replaces something rather than removes it.
    warn?: boolean;
    // Clicks inside keep do not take it back (a checkbox of the explanation).
    keep?: HTMLElement | null;
    // Only an icon (a row on a phone): armed, a check on plain red.
    icon?: IconName;
  } = $props();

  let el = $state<HTMLButtonElement>();

  $effect(() => {
    if (!armed) return;
    const down = (e: PointerEvent) => {
      const t = e.target as Node;
      if (el?.contains(t) || keep?.contains(t)) return;
      ondisarm();
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") ondisarm();
    };
    document.addEventListener("pointerdown", down, true);
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("pointerdown", down, true);
      document.removeEventListener("keydown", key);
    };
  });
</script>

<button
  bind:this={el}
  type="button"
  class="btn danger-outline"
  class:small={small && !icon}
  class:warn
  class:armed
  class:icon-only={!!icon}
  aria-label={icon ? (armed ? confirmLabel : label) : undefined}
  title={icon ? (armed ? confirmLabel : label) : undefined}
  onclick={() => (armed ? onconfirm() : onarm())}
>
  {#if icon}
    <Icon name={armed ? "check" : icon} size={18} />
  {:else}
    <!-- Both labels share one cell: the button is as wide as the longer. -->
    <span class="labels">
      <span class:hidden={armed}>{label}</span>
      <span class:hidden={!armed}>{confirmLabel}</span>
    </span>
  {/if}
</button>

<style>
  .labels {
    display: inline-grid;
  }
  .labels > span {
    grid-area: 1 / 1;
    text-align: center;
  }
  .hidden {
    visibility: hidden;
  }
  .btn.icon-only {
    width: 44px;
    height: 44px;
    padding: 0;
    border-radius: 8px;
  }
</style>
