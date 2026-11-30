<script lang="ts">
  // A thread (an alert, its repeats, then its resolution) beside its
  // channel: all its messages, oldest first, loaded from the server. Full
  // screen on a phone. Opened at /c/<slug>/t/<id>; the message <id> is
  // highlighted unless it is the latest.
  import { tick, untrack } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { dayLabel, duration, sameDay } from "../lib/format";
  import { outage, threadMode } from "../lib/model";
  import { channelPath, threadPath } from "../lib/router";
  import type { ChannelState, Message } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import { threadModeInfo, threadModeItems } from "../lib/threadmode";
  import ContextMenu from "./ContextMenu.svelte";
  import Icon from "./Icon.svelte";
  import MessageItem from "./MessageItem.svelte";
  import { swipe } from "../lib/swipe";
  import { cubicIn, cubicOut } from "svelte/easing";

  let { channel, id }: { channel: ChannelState; id: number } = $props();

  let messages = $state<Message[] | null>(null);
  let more = $state(false);
  let error = $state("");
  let list: HTMLDivElement | undefined = $state();

  const latest = $derived(messages?.at(-1));
  const key = $derived(latest?.thread_key ?? "");
  const lasted = $derived(
    latest ? (latest.outage_ms ?? outage({ message: latest, earlier: messages!.slice(0, -1) })) : null,
  );
  const summary = $derived.by(() => {
    if (!messages) return "";
    const n = messages.length;
    const count = more ? t("thread.lastMessages", { count: n }) : t("home.unread.messages", { count: n });
    if (lasted !== null) return `${count} · ${t("home.resolved.recovered", { duration: duration(lasted) })}`;
    return latest?.tone === "success" ? `${count} · ${t("home.resolved.plain")}` : count;
  });
  const heading = $derived(latest?.title || latest?.embeds?.[0]?.title || key || t("thread.title"));

  // The thread's notification mode, for every device ("": the channel's).
  const mode = $derived(threadMode(app.state, channel.id, key));
  const info = $derived(threadModeInfo(mode));
  let modeMenu = $state<{ x: number; y: number } | null>(null);
  function openModeMenu(e: MouseEvent): void {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    modeMenu = { x: r.right - 200, y: r.bottom + 4 };
  }

  let seq = 0;
  async function load(): Promise<void> {
    const mine = ++seq;
    try {
      const res = await api.thread(id);
      if (mine !== seq) return;
      messages = res.messages;
      more = res.more;
      error = "";
    } catch (e) {
      if (mine !== seq) return;
      error = app.failed(e);
    }
  }

  // Load, and load again when a message of the thread arrives or goes
  // away in the channel (the stream only updates the channel's messages).
  const cm = $derived(app.state.messages[channel.id]);
  const loaded = $derived(
    key && cm
      ? cm.messages
          .filter((m) => m.thread_key === key)
          .map((m) => m.id)
          .join(",")
      : "",
  );
  $effect(() => {
    void id;
    void loaded;
    void load();
  });

  // A message of the thread was deleted (or pruned): it goes, even when
  // the channel had not loaded it. If the link pointed to it, it points to
  // the latest one left; with none left, the thread closes.
  $effect(() => {
    const r = app.removed;
    if (!r || r.channel !== channel.id) return;
    untrack(() => {
      if (!messages) return;
      const gone = (mid: number) => mid === r.id || (r.upTo !== undefined && mid <= r.upTo);
      if (!messages.some((m) => gone(m.id))) return;
      messages = messages.filter((m) => !gone(m.id));
      const last = messages.at(-1);
      if (!last) close();
      else if (gone(id)) app.replace(threadPath(channel.slug, last.id));
    });
  });

  // Show the message the link points to, else the latest.
  let placed = 0;
  $effect(() => {
    if (!messages || !list || placed === id) return;
    placed = id;
    void tick().then(() => {
      const el = list?.querySelector<HTMLElement>(`#m${id}`);
      if (el && messages?.at(-1)?.id !== id) {
        el.scrollIntoView({ block: "center" });
        el.classList.add("focus");
        setTimeout(() => el.classList.remove("focus"), 2500);
      } else if (list) list.scrollTop = list.scrollHeight;
    });
  });

  // The panel slides in from the right (over the channel on a phone),
  // unless the system asks for less motion. It slides out the same way,
  // unless a swipe already took it out; on a wider screen, the channel
  // gives the room and takes it back meanwhile (ChannelView).
  const reduced = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
  const slide = (t: number) => `transform: translateX(${(1 - t) * 100}%)`;
  function slideIn(_node: Element) {
    if (reduced()) return { duration: 0 };
    return { duration: 220, easing: cubicOut, css: slide };
  }
  let swiped = false;
  function slideOut(_node: Element) {
    if (swiped || reduced()) return { duration: 0 };
    return { duration: 180, easing: cubicIn, css: slide };
  }

  function close(): void {
    app.navigate(channelPath(channel.slug));
  }

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape" && !app.searchOpen) close();
  }
</script>

<svelte:window onkeydown={onKey} />

<!-- On a phone, a swipe to the right goes back to the channel beneath. -->
<aside
  class="thread-panel"
  aria-label={t("thread.title")}
  in:slideIn|global
  out:slideOut
  use:swipe={{ dir: 1, enabled: () => true, onStart: () => {}, onCommit: () => ((swiped = true), close()), onEnd: () => {} }}
>
  <header>
    <button class="back" onclick={close} aria-label={t("thread.back")}><Icon name="back" size={22} /></button>
    <div class="titles">
      <h2>{heading}</h2>
      {#if summary}<p>{summary}</p>{/if}
    </div>
    {#if key}
      <button
        class="mode"
        class:on={mode !== ""}
        onclick={openModeMenu}
        aria-haspopup="menu"
        aria-label={t("thread.notifications.current", { mode: info.label.toLowerCase() })}
        title={t("thread.notifications.allCurrent", { mode: info.label.toLowerCase() })}
      >
        <Icon name={info.icon} size={18} />
      </button>
    {/if}
    <button class="close" onclick={close} aria-label={t("thread.close")} title={t("thread.closeEsc")}><Icon name="close" /></button>
  </header>
  <div class="list" bind:this={list}>
    {#if error}
      <p class="hint">{error}</p>
    {:else if !messages}
      <p class="hint">{t("common.loading")}</p>
    {:else}
      {#if more}
        <p class="hint">{t("thread.olderHidden")}</p>
      {/if}
      {#each messages as m, i (m.id)}
        {@const prev = messages[i - 1]}
        {#if !prev || !sameDay(prev.created_at, m.created_at)}
          <div class="day"><span>{dayLabel(m.created_at)}</span></div>
        {/if}
        <MessageItem message={m} />
      {/each}
    {/if}
  </div>
</aside>

{#if modeMenu}
  <ContextMenu
    {...modeMenu}
    items={threadModeItems(mode, (m) => void app.setThreadMode(channel.id, key, m))}
    close={() => (modeMenu = null)}
  />
{/if}

<style>
  .thread-panel {
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
    background: var(--bg);
    /* Set apart from the channel: a line and a shadow over it. */
    border-left: 1px solid var(--border);
    box-shadow: -6px 0 18px rgb(0 0 0 / 0.22);
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: 48px;
    padding: 0 0.5rem 0 1rem;
    border-bottom: 1px solid var(--bg-deep);
    flex: none;
  }
  .titles {
    min-width: 0;
    flex: 1;
  }
  h2 {
    margin: 0;
    font-size: 0.95rem;
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .titles p {
    margin: 0;
    font-size: 0.75rem;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .mode {
    display: grid;
    place-items: center;
    padding: 0.35rem;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .mode:hover {
    color: var(--text);
    background: var(--bg-hover);
  }
  .mode.on {
    color: var(--text);
  }
  .close {
    padding: 0.35rem 0.5rem;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .close:hover {
    color: var(--text);
    background: var(--bg-hover);
  }
  /* As on the home page: a chevron in a 44px touch target. */
  .back {
    display: none;
    place-items: center;
    width: 44px;
    height: 44px;
    color: var(--text);
  }
  .list {
    flex: 1;
    overflow-y: auto;
  }
  .list > :global(article.message:last-of-type) {
    padding-bottom: 1.4rem;
  }
  .list :global(.day + .message) {
    border-top-color: transparent;
  }
  .hint {
    color: var(--text-muted);
    padding: 1rem;
    margin: 0;
  }
  .day {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin: 1rem 1rem 0.25rem;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--text-muted);
  }
  .day::before,
  .day::after {
    content: "";
    flex: 1;
    height: 1px;
    background: var(--border);
  }
  @media (max-width: 760px) {
    .thread-panel {
      border-left: none;
    }
    .back {
      display: grid;
      /* Its 44px box starts near the edge, as on the home page. */
      margin-left: -0.75rem;
    }
    .close {
      display: none;
    }
  }
</style>
