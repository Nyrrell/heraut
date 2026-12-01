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
  .thread {
    --c: var(--tone, var(--accent));
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    max-width: 100%;
    min-height: 30px;
    margin-top: 0.5rem;
    padding: 0.3rem 0.7rem;
    border: 1px solid color-mix(in srgb, var(--c) 45%, var(--border));
    border-radius: 8px;
    background: color-mix(in srgb, var(--c) 10%, var(--bg-side));
    color: var(--text);
    font-size: 0.82rem;
    text-align: left;
    cursor: pointer;
  }
  .thread :global(svg) {
    flex: none;
    color: var(--c);
  }
  .thread:hover {
    border-color: var(--c);
    background: color-mix(in srgb, var(--c) 18%, var(--bg-side));
  }
  .thread.open {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .text {
    min-width: 0;
  }
  strong {
    color: var(--text-strong);
  }
  .state {
    color: var(--text);
  }
  .since {
    color: var(--text-muted);
  }
  /* Phone: shorter, on two lines at most. */
  @media (max-width: 760px) {
    .since {
      display: none;
    }
  }
  .go {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 2px;
    margin-left: 0.25rem;
    color: var(--c);
    font-weight: 600;
    white-space: nowrap;
  }
</style>
