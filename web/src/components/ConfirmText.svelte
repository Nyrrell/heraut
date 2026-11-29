<script lang="ts">
  // What an armed ConfirmButton will do, on its own line below the row
  // (the buttons stay where they are).
  import type { Snippet } from "svelte";

  let {
    children,
    warn = false,
    el = $bindable(null),
  }: { children: Snippet; warn?: boolean; el?: HTMLElement | null } = $props();
</script>

<div class="confirm-text" class:warn bind:this={el}>
  {@render children()}
</div>

<style>
  .confirm-text {
    flex-basis: 100%;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font-size: 0.85rem;
    color: var(--danger);
  }
  .warn {
    color: var(--warn-strong);
  }
  .confirm-text :global(p) {
    margin: 0;
  }
</style>
