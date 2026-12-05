<script lang="ts">
  // A filter of the search: a button that shows its value ("Tonalité :
  // Erreur"), and opens a small panel under it to change it. The panel stays
  // open while one picks several values; a click elsewhere or Escape closes
  // it (Escape then does not close the search too).
  import type { Snippet } from "svelte";
  import Portal from "./Portal.svelte";
  import Icon from "./Icon.svelte";

  let {
    label,
    value = "",
    children,
  }: {
    label: string;
    // The chosen value, shown after the label; empty: none.
    value?: string;
    children: Snippet;
  } = $props();

  let open = $state(false);
  let button: HTMLButtonElement | undefined = $state();
  let panel: HTMLDivElement | undefined = $state();
  let pos = $state({ x: 0, y: 0 });

  function toggle(): void {
    if (open) return void (open = false);
    const r = button!.getBoundingClientRect();
    pos = { x: r.left, y: r.bottom + 6 };
    open = true;
  }

  $effect(() => {
    if (!open || !panel) return;
    // Kept inside the window.
    const r = panel.getBoundingClientRect();
    if (r.right > innerWidth - 8) pos = { ...pos, x: Math.max(8, innerWidth - 8 - r.width) };
    panel.querySelector<HTMLElement>("input, button")?.focus();
    const away = (e: Event) => {
      if (!panel?.contains(e.target as Node) && !button?.contains(e.target as Node)) open = false;
    };
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      open = false;
      button?.focus();
    };
    const t = setTimeout(() => window.addEventListener("pointerdown", away, true));
    window.addEventListener("keydown", key, true);
    window.addEventListener("resize", close);
    return () => {
      clearTimeout(t);
      window.removeEventListener("pointerdown", away, true);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("resize", close);
    };
  });
  const close = () => (open = false);
</script>

<button bind:this={button} type="button" class="filter" class:set={!!value} aria-haspopup="true" aria-expanded={open} onclick={toggle}>
  {label}{#if value}{" : "}<strong>{value}</strong>{/if}
  <Icon name="chevron" size={14} />
</button>
{#if open}
  <Portal>
    <div bind:this={panel} class="filter-panel" role="group" aria-label={label} style:left="{pos.x}px" style:top="{pos.y}px">
      {@render children()}
    </div>
  </Portal>
{/if}

<style>
  .filter {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 32px;
    padding: 0 10px 0 12px;
    border: 1px solid var(--border);
    border-radius: 8px;
    font-size: 0.8125rem;
    white-space: nowrap;
    color: var(--text-muted);
  }
  .filter:hover,
  .filter[aria-expanded="true"] {
    background: var(--bg-hover);
    color: var(--text);
  }
  .filter.set {
    border-color: var(--border-over);
    background: var(--bg-active);
    color: var(--text);
  }
  .filter strong {
    color: var(--text-strong);
    font-weight: 600;
  }
  .filter-panel {
    position: fixed;
    z-index: 60;
    min-width: 200px;
    max-width: calc(100vw - 16px);
    max-height: 60vh;
    overflow-y: auto;
    padding: 6px;
    background: var(--bg-over);
    border: 1px solid var(--border-over);
    border-radius: 10px;
    box-shadow: var(--shadow-over);
  }
</style>
