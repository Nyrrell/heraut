<script lang="ts">
  // Under the latest message of a thread (an alert, then its "resolved"),
  // inside its block: what it follows. A click opens the thread beside the
  // channel (ThreadPanel), a second one closes it.
  import { app } from "../lib/app.svelte";
  import { duration, shortDate } from "../lib/format";
  import { outage } from "../lib/model";
  import { channelPath, threadPath } from "../lib/router";
  import type { Message } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import Icon from "./Icon.svelte";

  let { slug, latest, earlier }: { slug: string; latest: Message; earlier: Message[] } = $props();

  // A resolution says how long the trouble lasted, which tools such as
  // Gatus do not. A success that follows no alert (a backup that went
  // well again) has nothing to resolve: no state.
  // The server's figure counts alerts not loaded here; the local one serves
  // messages older than it.
  const lasted = $derived(latest.outage_ms ?? outage({ message: latest, earlier }));
  const count = $derived(t("thread.earlier", { count: earlier.length }));
  const state = $derived(lasted !== null ? t("home.resolved.recovered", { duration: duration(lasted) }) : "");
  const since = $derived(shortDate(earlier[0].created_at));
  const open = $derived(
    app.route.thread !== null && (app.route.thread === latest.id || earlier.some((m) => m.id === app.route.thread)),
  );

  function toggle(): void {
    app.navigate(open ? channelPath(slug) : threadPath(slug, latest.id));
  }
</script>

<button class="thread" class:open onclick={toggle} aria-pressed={open} title={open ? t("thread.close") : t("thread.open")}>
  <Icon name="thread" size={16} />
  <span class="text">
    <strong>{count}</strong>
    {#if state}<span class="state">· {state}</span>{/if}
    <span class="since">{t("thread.since", { date: since })}</span>
  </span>
  <span class="go">{open ? t("common.close") : t("thread.see")}<Icon name="forward" size={14} /></span>
</button>

<style>
  /* In a card: a band along its bottom, in the thread's tone. Elsewhere: a
     framed line of the same look, out to the message's padding, so that its
     edges line up with the cards around it. */
  .thread {
    --c: var(--tone, var(--accent));
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 36px;
    margin: 4px -16px 0;
    padding: 0 16px;
    border: 1px solid color-mix(in srgb, var(--c) 25%, transparent);
    border-radius: 8px;
    background: color-mix(in srgb, var(--c) 8%, transparent);
    color: var(--text);
    text-align: left;
    cursor: pointer;
    transition: background-color var(--dur-fast) ease-out;
  }
  :global(.card) .thread {
    margin: 4px -16px -14px;
    padding: 0 16px;
    border: 0;
    border-top: 1px solid color-mix(in srgb, var(--c) 22%, transparent);
    border-radius: 0 0 9px 9px;
    background: color-mix(in srgb, var(--c) 10%, transparent);
  }
  .thread :global(svg) {
    flex: none;
    color: var(--c);
  }
  .thread:hover,
  :global(.card) .thread:hover {
    background: color-mix(in srgb, var(--c) 16%, transparent);
  }
  .thread.open,
  :global(.card) .thread.open {
    background: color-mix(in srgb, var(--c) 20%, transparent);
  }
  .text {
    min-width: 0;
  }
  strong {
    font-weight: 550;
    color: var(--c);
  }
  .state {
    color: var(--text);
  }
  .since {
    color: var(--text-muted);
  }
  .go {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin-left: auto;
    color: var(--c);
    font-weight: 550;
    white-space: nowrap;
  }
  @container (max-width: 560px) {
    .since {
      display: none;
    }
    /* The message has no padding on the left there, 15px on the right. */
    .thread {
      margin: 4px -15px 0 0;
      padding: 0 14px;
    }
    :global(.card) .thread {
      margin: 4px -14px -12px;
      padding: 0 14px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .thread {
      transition: none;
    }
  }
</style>
