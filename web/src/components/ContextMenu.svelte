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
    // A line before it, between two groups.
    separator?: boolean;
    // A small title before it: its group's name (a line comes with it).
    section?: string;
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
  {#if sheet}
    <span class="handle" aria-hidden="true"></span>
    {#if title}<p class="title">{title}</p>{/if}
  {/if}
  {#each items as item, i (item.label)}
    {#if i > 0 && (item.separator || item.section)}<div class="sep" role="separator"></div>{/if}
    {#if item.section}<p class="section" aria-hidden="true">{item.section}</p>{/if}
    <button
      role={item.checked === undefined ? "menuitem" : "menuitemradio"}
      aria-checked={item.checked}
      class:danger={item.danger}
      disabled={!!item.disabled}
      title={item.disabled || undefined}
      onclick={() => run(item)}
    >
      {#if item.icon}<Icon name={item.icon} size={sheet ? 20 : 16} />{:else}<span class="no-icon" class:sheet-gap={sheet}></span>{/if}
      <span class="label">{item.label}</span>
      {#if item.checked}<span class="checked"><Icon name="check" size={sheet ? 18 : 16} /></span>{/if}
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
    min-width: 220px;
    max-width: calc(100vw - 16px);
    padding: 6px;
    border: 1px solid var(--border-over);
    border-radius: 10px;
    background: var(--bg-over);
    box-shadow: var(--shadow-over);
    font-size: 0.875rem;
  }
  button {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 32px;
    padding: 0 10px;
    border-radius: 6px;
    color: var(--text);
    text-align: left;
  }
  button :global(svg) {
    flex: none;
    color: var(--text-muted);
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button:hover:not(:disabled),
  button:focus-visible {
    background: var(--bg-hover);
    color: var(--text-strong);
    outline: none;
  }
  button:hover:not(:disabled) :global(svg),
  button:focus-visible :global(svg) {
    color: var(--text-strong);
  }
  button.danger,
  button.danger :global(svg) {
    color: var(--danger);
  }
  button.danger:hover:not(:disabled),
  button.danger:focus-visible {
    background: color-mix(in srgb, var(--danger) 14%, transparent);
    color: var(--danger);
  }
  button.danger:hover:not(:disabled) :global(svg),
  button.danger:focus-visible :global(svg) {
    color: var(--danger);
  }
  button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .checked {
    display: flex;
    margin-left: 12px;
  }
  .checked :global(svg) {
    color: var(--text-strong);
  }
  .no-icon {
    flex: none;
    width: 16px;
  }
  .no-icon.sheet-gap {
    width: 20px;
  }
  .sep {
    height: 1px;
    margin: 6px 4px;
    background: var(--border);
  }
  .section {
    margin: 4px 10px 2px;
    font-size: 0.6875rem;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 54;
    background: rgb(0 0 0 / 0.5);
  }
  /* Touch: a sheet from the bottom, with a handle and its title. */
  .menu.sheet {
    left: 0;
    right: 0;
    bottom: 0;
    max-width: none;
    padding: 8px 10px calc(12px + env(safe-area-inset-bottom));
    border: none;
    border-top: 1px solid var(--border-over);
    border-radius: 16px 16px 0 0;
    font-size: 1rem;
  }
  .handle {
    display: block;
    width: 36px;
    height: 4px;
    margin: 0 auto 10px;
    border-radius: 2px;
    background: var(--border-over);
  }
  .title {
    margin: 0 8px 8px;
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sheet button {
    gap: 14px;
    min-height: 48px;
    padding: 0 12px;
    border-radius: 10px;
    color: var(--text-strong);
  }
  .sheet .section {
    margin: 6px 12px 4px;
  }
  /* No hover on touch: only the press shows. */
  .sheet button:hover:not(:disabled),
  .sheet button:focus-visible {
    background: none;
  }
  .sheet button:active:not(:disabled) {
    background: var(--bg-hover);
  }
</style>
