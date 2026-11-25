<script lang="ts">
  // The earlier messages of a thread (an alert, then its "resolved"),
  // folded under the latest one. Opened by itself when a link points to one
  // of them.
  import { app } from "../lib/app.svelte";
  import { duration, shortDate } from "../lib/format";
  import { outage } from "../lib/model";
  import type { Message } from "../lib/types";
  import MessageItem from "./MessageItem.svelte";

  let { latest, earlier }: { latest: Message; earlier: Message[] } = $props();

  // svelte-ignore state_referenced_locally
  let open = $state(earlier.some((m) => m.id === app.route.message));

  // A resolution says how long the trouble lasted, which tools such as
  // Gatus do not.
  // The server's figure counts alerts not loaded here; the local one serves
  // messages older than it.
  const lasted = $derived(latest.outage_ms ?? outage({ message: latest, earlier }));
  const label = $derived(
    (earlier.length === 1 ? "1 message précédent" : `${earlier.length} messages précédents`) +
      (lasted !== null ? ` · rétabli après ${duration(lasted)}` : latest.tone === "success" ? " · résolu" : ""),
  );
  const since = $derived(shortDate(earlier[0].created_at));
</script>

<div class="thread">
  <button class="toggle" onclick={() => (open = !open)} aria-expanded={open}>
    <span class="arrow">{open ? "▾" : "▸"}</span>
    {label}
    <span class="since">depuis {since}</span>
  </button>
  {#if open}
    <div class="earlier">
      {#each earlier as m (m.id)}
        <MessageItem message={m} />
      {/each}
    </div>
  {/if}
</div>

<style>
  .thread {
    margin: -0.25rem 0 0.5rem 3.5rem;
  }
  .toggle {
    background: none;
    border: none;
    padding: 0.15rem 0.25rem;
    color: var(--text-muted);
    font-size: 0.8rem;
    cursor: pointer;
    border-radius: 4px;
  }
  .toggle:hover {
    color: var(--text);
    background: var(--bg-hover);
  }
  .arrow {
    display: inline-block;
    width: 0.8rem;
  }
  .since {
    opacity: 0.7;
  }
  .earlier {
    margin-top: 0.25rem;
    border-left: 2px solid var(--border);
    opacity: 0.75;
  }
</style>
