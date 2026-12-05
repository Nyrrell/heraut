<script lang="ts" module>
  import type { IconName } from "./Icon.svelte";
  export interface MenuItem {
    label: string;
    icon?: IconName;
    danger?: boolean;
    // Shown greyed, with the reason as a tooltip.
    disabled?: string | false;
    // A choice among others: the current one shows a check.
    checked?: boolean;
    action: () => void;
  }
</script>

<script lang="ts">
  // A right-click menu at the pointer, kept inside the window. Any click
  // elsewhere, Escape, a scroll or a resize closes it. On touch (sheet), a
  // panel from the bottom of the screen with a title, like the message
  // actions.
  import { onMount } from "svelte";
  import { portal } from "../lib/portal";
  import Icon from "./Icon.svelte";

  let {
    x,
    y,
    items,
    close,
    sheet = false,
    title = "",
  }: { x: number; y: number; items: MenuItem[]; close: () => void; sheet?: boolean; title?: string } = $props();
  let el: HTMLDivElement | undefined = $state();
  // svelte-ignore state_referenced_locally
  let pos = $state({ x, y });

  onMount(() => {
    if (!el) return;
    if (sheet) return;
    const r = el.getBoundingClientRect();
    pos = {
      x: Math.max(4, Math.min(x, innerWidth - r.width - 4)),
      y: Math.max(4, Math.min(y, innerHeight - r.height - 4)),
    };
    el.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
    const away = (e: Event) => {
      if (!el?.contains(e.target as Node)) close();
    };
    // Registered after the event that opened the menu.
    const t = setTimeout(() => {
      window.addEventListener("pointerdown", away, true);
      window.addEventListener("contextmenu", away, true);
      window.addEventListener("scroll", close, true);
      window.addEventListener("resize", close);
      window.addEventListener("blur", close);
    });
    return () => {
      clearTimeout(t);
      window.removeEventListener("pointerdown", away, true);
      window.removeEventListener("contextmenu", away, true);
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("resize", close);
      window.removeEventListener("blur", close);
    };
  });

  function run(item: MenuItem) {
    close();
    item.action();
  }

  // Up and down move between the entries.
  function keys(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
      return;
    }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const all = [...(el?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") ?? [])];
    const i = all.indexOf(document.activeElement as HTMLButtonElement);
    all[(i + (e.key === "ArrowDown" ? 1 : -1) + all.length) % all.length]?.focus();
  }
</script>

<!-- One root, moved as a whole (see portal.ts). -->
<div class="menu-root" use:portal>
{#if sheet}
  <div class="backdrop" role="presentation" onclick={close}></div>
{/if}
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class="menu"
  class:sheet
  role="menu"
  tabindex="-1"
  bind:this={el}
  style:left={sheet ? undefined : `${pos.x}px`}
  style:top={sheet ? undefined : `${pos.y}px`}
  onkeydown={keys}
  oncontextmenu={(e) => e.preventDefault()}
>
  {#if sheet && title}<p class="title">{title}</p>{/if}
  {#each items as item (item.label)}
    <button
      role={item.checked === undefined ? "menuitem" : "menuitemradio"}
      aria-checked={item.checked}
      class:danger={item.danger}
      disabled={!!item.disabled}
      title={item.disabled || undefined}
      onclick={() => run(item)}
    >
      {#if item.icon}<Icon name={item.icon} size={sheet ? 20 : 16} />{:else}<span class="no-icon"></span>{/if}
      {item.label}
      {#if item.checked}<span class="checked"><Icon name="check" size={sheet ? 18 : 14} /></span>{/if}
    </button>
  {/each}
</div>
</div>

<style>
  .menu-root {
    display: contents;
  }
  .menu {
    position: fixed;
    z-index: 55;
    min-width: 200px;
    padding: 0.3rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-deep);
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.4);
    font-size: 0.9rem;
  }
  button {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.45rem 0.6rem;
    border-radius: 4px;
    color: var(--text);
    text-align: left;
  }
  button:hover:not(:disabled),
  button:focus-visible {
    background: var(--accent);
    color: var(--accent-text);
    outline: none;
  }
  button.danger {
    color: var(--danger);
  }
  button.danger:hover:not(:disabled),
  button.danger:focus-visible {
    background: var(--danger);
    color: var(--on-danger);
  }
  button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .checked {
    display: flex;
    margin-left: auto;
    padding-left: 1rem;
  }
  .no-icon {
    width: 16px;
  }
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 54;
    background: rgb(0 0 0 / 0.45);
  }
  .menu.sheet {
    left: 0;
    right: 0;
    bottom: 0;
    padding: 0.75rem 0.75rem calc(0.75rem + env(safe-area-inset-bottom));
    border: none;
    border-radius: 14px 14px 0 0;
    background: var(--bg-side);
    box-shadow: 0 -4px 16px rgb(0 0 0 / 0.3);
    font-size: 1rem;
  }
  .title {
    margin: 0 0.5rem 0.5rem;
    font-size: 0.85rem;
    color: var(--text-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sheet button {
    gap: 0.75rem;
    padding: 0.8rem 0.75rem;
    border-radius: 8px;
    color: var(--text-strong);
  }
  .sheet button.danger {
    color: var(--danger);
  }
  /* No hover on touch: only the press shows. */
  .sheet button:hover:not(:disabled),
  .sheet button:focus-visible {
    background: none;
    color: var(--text-strong);
  }
  .sheet button.danger:hover:not(:disabled),
  .sheet button.danger:focus-visible {
    background: none;
    color: var(--danger);
  }
  .sheet button:active:not(:disabled) {
    background: var(--bg-hover);
  }
</style>
