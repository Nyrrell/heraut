<script lang="ts" module>
  import type { IconName } from "./Icon.svelte";
  export interface MenuItem {
    label: string;
    icon?: IconName;
    danger?: boolean;
    // Shown greyed, with the reason as a tooltip.
    disabled?: string | false;
    action: () => void;
  }
</script>

<script lang="ts">
  // A right-click menu at the pointer, kept inside the window. Any click
  // elsewhere, Escape, a scroll or a resize closes it.
  import { onMount } from "svelte";
  import { portal } from "../lib/portal";
  import Icon from "./Icon.svelte";

  let { x, y, items, close }: { x: number; y: number; items: MenuItem[]; close: () => void } = $props();
  let el: HTMLDivElement | undefined = $state();
  // svelte-ignore state_referenced_locally
  let pos = $state({ x, y });

  onMount(() => {
    if (!el) return;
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

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class="menu"
  role="menu"
  tabindex="-1"
  bind:this={el}
  use:portal
  style:left="{pos.x}px"
  style:top="{pos.y}px"
  onkeydown={keys}
  oncontextmenu={(e) => e.preventDefault()}
>
  {#each items as item (item.label)}
    <button
      role="menuitem"
      class:danger={item.danger}
      disabled={!!item.disabled}
      title={item.disabled || undefined}
      onclick={() => run(item)}
    >
      {#if item.icon}<Icon name={item.icon} size={16} />{:else}<span class="no-icon"></span>{/if}
      {item.label}
    </button>
  {/each}
</div>

<style>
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
    color: #fff;
    outline: none;
  }
  button.danger {
    color: var(--danger);
  }
  button.danger:hover:not(:disabled),
  button.danger:focus-visible {
    background: var(--danger);
    color: #fff;
  }
  button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .no-icon {
    width: 16px;
  }
</style>
