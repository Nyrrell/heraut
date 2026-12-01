<script lang="ts">
  // The buttons of a message. An http one asks the server to call its
  // target (with a second click first when it must be confirmed); a done
  // one is greyed for good; a failed one says why and can be tried again.
  import { app } from "../lib/app.svelte";
  import { actionKey, actionState, doneLabel } from "../lib/actions";
  import { fullDate } from "../lib/format";
  import { safeUrl } from "../lib/embed";
  import type { MessageAction } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import Icon from "./Icon.svelte";

  let { id, actions, readonly = false }: { id: number; actions: MessageAction[]; readonly?: boolean } = $props();

  // The button waiting for its confirmation click (for a few seconds).
  let confirming = $state<number | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;

  function current(i: number, a: MessageAction): MessageAction {
    return app.actions[actionKey(id, i)] ?? a;
  }

  function press(i: number, a: MessageAction) {
    if (readonly) return;
    if (a.confirm && confirming !== i) {
      confirming = i;
      clearTimeout(timer);
      timer = setTimeout(() => (confirming = null), 4000);
      return;
    }
    confirming = null;
    clearTimeout(timer);
    void app.runAction(id, i, a);
  }
</script>

<div class="buttons">
  {#each actions as raw, i (i)}
    {@const a = current(i, raw)}
    {#if a.type === "view"}
      {@const href = safeUrl(a.url)}
      {#if href}
        <a class="button" {href} target="_blank" rel="noopener noreferrer" title={href}
          >{a.label}<Icon name="external" size={13} /></a
        >
      {/if}
    {:else}
      {@const state = actionState(a, !!app.running[actionKey(id, i)], confirming === i)}
      <span class="item">
        <button
          class="button {state}"
          disabled={readonly || state === "done" || state === "running"}
          title={state === "done" && a.done_at ? fullDate(a.done_at) : undefined}
          onclick={() => press(i, a)}
        >
          {#if state === "done"}<Icon name="check" size={13} />{/if}
          {state === "confirm" ? `${a.label} ?` : a.label}
          {#if state === "running"}<span class="spinner" aria-label={t("action.running")}></span>{/if}
        </button>
        {#if state === "done" && a.done_at}
          <small class="note">{doneLabel(a.done_at)}</small>
        {:else if state === "failed"}
          <small class="note error" title={a.error_at ? fullDate(a.error_at) : undefined}>{t("action.failed", { error: a.error ?? "" })}</small>
        {:else if state === "confirm"}
          <small class="note">{t("action.clickAgain")}</small>
        {/if}
      </span>
    {/if}
  {/each}
</div>

<style>
  .buttons {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 0.75rem;
    margin-top: 0.4rem;
  }
  .item {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
  }
  .button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    min-height: 2rem;
    padding: 0 0.8rem;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-active);
    color: var(--text-strong);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 500;
    text-decoration: none;
    cursor: pointer;
  }
  .button:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--text-faint);
  }
  /* The usual background and a coloured border, kept under the pointer:
     the second click lands where the first did, and a tap leaves :hover
     on. */
  .button.confirm,
  .button.confirm:hover:not(:disabled) {
    border-color: var(--warn-strong);
  }
  .button.failed,
  .button.failed:hover:not(:disabled) {
    border-color: var(--danger);
  }
  .button.done {
    cursor: default;
    opacity: 0.55;
  }
  .button.done :global(svg) {
    color: var(--ok);
  }
  .button.running {
    cursor: progress;
  }
  .note {
    color: var(--text-muted);
    font-size: 0.8rem;
  }
  .note.error {
    color: var(--danger);
  }
  .spinner {
    width: 0.8rem;
    height: 0.8rem;
    border: 2px solid currentColor;
    border-right-color: transparent;
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation-duration: 2.4s;
    }
  }
</style>
