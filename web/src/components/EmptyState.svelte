<script lang="ts">
  // An empty screen or list: an icon in a tile, what is (not) there, what to
  // do about it, and at most one action.
  import type { Snippet } from "svelte";

  let {
    icon,
    title,
    hint,
    action,
    compact = false,
  }: {
    icon: Snippet;
    title: string;
    hint?: Snippet;
    action?: Snippet;
    // In a narrow column (the sidebar): smaller, with less room around.
    compact?: boolean;
  } = $props();
</script>

<div class="empty-state" class:compact>
  <span class="tile" aria-hidden="true">{@render icon()}</span>
  <p class="title">{title}</p>
  {#if hint}<p class="hint">{@render hint()}</p>{/if}
  {#if action}<div class="action">{@render action()}</div>{/if}
</div>

<style>
  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    max-width: 24rem;
    margin: auto;
    padding: 32px 16px;
    text-align: center;
  }
  .compact {
    padding: 24px 12px;
  }
  .tile {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin-bottom: 8px;
    border-radius: 14px;
    background: var(--bg-raised);
    border: 1px solid var(--border);
    color: var(--text-muted);
  }
  .compact .tile {
    width: 40px;
    height: 40px;
    border-radius: 12px;
  }
  .title {
    margin: 0;
    font-weight: 600;
    color: var(--text-strong);
  }
  .hint {
    margin: 0;
    font-size: 0.875rem;
    color: var(--text-muted);
    text-wrap: pretty;
  }
  .action {
    margin-top: 12px;
  }
</style>
