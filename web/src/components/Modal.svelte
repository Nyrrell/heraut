<script lang="ts">
  // A dialog over the page: Escape or a click beside it closes it.
  import type { Snippet } from "svelte";
  import { portal } from "../lib/portal";
  import Icon from "./Icon.svelte";
  import { t } from "../lib/i18n.svelte";

  let { title, close, children }: { title: string; close: () => void; children: Snippet } = $props();
</script>

<div class="modal-root" use:portal>
  <div class="backdrop" role="presentation" onclick={close}></div>
  <div class="modal" role="dialog" aria-modal="true" aria-label={title}>
    <header>
      <h2>{title}</h2>
      <button class="close" onclick={close} aria-label={t("common.close")}><Icon name="close" /></button>
    </header>
    <div class="body">{@render children()}</div>
  </div>
</div>

<svelte:window onkeydown={(e) => e.key === "Escape" && close()} />

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 60;
    background: rgb(0 0 0 / 0.45);
  }
  .modal {
    position: fixed;
    z-index: 61;
    top: 10vh;
    left: 50%;
    transform: translateX(-50%);
    width: min(560px, calc(100% - 32px));
    max-height: 80vh;
    display: flex;
    flex-direction: column;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: 0 12px 40px rgb(0 0 0 / 0.4);
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.85rem 1rem 0.5rem;
  }
  h2 {
    flex: 1;
    margin: 0;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .close {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .body {
    padding: 0.25rem 1rem 1rem;
    overflow-y: auto;
  }
  /* Phones: from the top, the full width (room for the keyboard). */
  @media (max-width: 760px) {
    .modal {
      top: 0;
      width: 100%;
      max-height: 100%;
      border-radius: 0 0 10px 10px;
      border-top: none;
    }
  }
</style>
