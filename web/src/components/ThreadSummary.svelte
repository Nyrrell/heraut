<script lang="ts">
  // Under the latest message of a thread (an alert, then its "resolved"),
  // what it follows; a click opens the thread beside the channel
  // (ThreadPanel), a second one closes it.
  import { app } from "../lib/app.svelte";
  import { duration, shortDate } from "../lib/format";
  import { outage } from "../lib/model";
  import { channelPath, threadPath } from "../lib/router";
  import type { Message } from "../lib/types";

  let { slug, latest, earlier }: { slug: string; latest: Message; earlier: Message[] } = $props();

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
  const open = $derived(
    app.route.thread !== null && (app.route.thread === latest.id || earlier.some((m) => m.id === app.route.thread)),
  );

  function toggle(): void {
    app.navigate(open ? channelPath(slug) : threadPath(slug, latest.id));
  }
</script>

<div class="thread">
  <button class="toggle" class:open onclick={toggle} aria-pressed={open}>
    {label}
    <span class="since">depuis {since}</span>
    <span class="arrow">›</span>
  </button>
</div>

<style>
  .thread {
    margin: -0.25rem 0 0.5rem 3.5rem;
  }
  .toggle {
    background: none;
    border: none;
    padding: 0.15rem 0.4rem;
    color: var(--text-muted);
    font-size: 0.8rem;
    cursor: pointer;
    border-radius: 4px;
  }
  .toggle:hover {
    color: var(--text);
    background: var(--bg-hover);
  }
  .toggle.open {
    color: var(--text-strong);
    background: var(--bg-active);
  }
  .since {
    opacity: 0.7;
  }
  .arrow {
    margin-left: 0.15rem;
  }
</style>
