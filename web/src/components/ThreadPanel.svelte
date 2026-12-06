<script lang="ts">
  // A thread (an alert, its repeats, then its resolution) beside its
  // channel: all its messages, oldest first, loaded from the server. Full
  // screen on a phone. Opened at /c/<slug>/t/<id>; the message <id> is
  // highlighted unless it is the latest.
  import { tick, untrack } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { dayHeading, duration, sameDay, shortDate } from "../lib/format";
  import { outage, threadMode } from "../lib/model";
  import { channelPath, threadPath } from "../lib/router";
  import type { ChannelState, Message } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import { threadModeInfo, threadModeItems } from "../lib/threadmode";
  import ContextMenu from "./ContextMenu.svelte";
  import EmptyState from "./EmptyState.svelte";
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
    // A success that follows no alert has nothing to resolve: no state.
    return lasted !== null ? `${count} · ${t("home.resolved.recovered", { duration: duration(lasted) })}` : count;
  });
  // The thread's tone (its latest message's), and since when it runs.
  const TONE_ICON = { error: "toneError", warning: "toneWarning", success: "toneSuccess", info: "toneInfo" } as const;
  const tone = $derived(latest ? (latest.tone ?? (latest.priority === "urgent" ? "error" : null)) : null);
  const since = $derived(messages?.length ? t("thread.since", { date: shortDate(messages[0].created_at) }) : "");
  const about = $derived([t("thread.title"), channel.name, summary].filter(Boolean).join(" · "));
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

  // Not loaded for want of network: load once the connection is back.
  $effect(() => {
    if (app.link === "live" && !messages && error) untrack(() => void load());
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
      <h2 data-tone={tone}>
        {#if tone}<span class="tone"><Icon name={TONE_ICON[tone]} size={18} /></span>{/if}<span class="name">{heading}</span>
      </h2>
      <p>{about}{#if since}<span class="since">{" " + since}</span>{/if}</p>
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
    {#if !messages && (app.link === "offline" || (app.link !== "live" && error))}
      <EmptyState title={t("offline.notLoaded")}>
        {#snippet icon()}<Icon name="thread" />{/snippet}
        {#snippet hint()}{t("offline.thread")}{/snippet}
      </EmptyState>
    {:else if error}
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
          {@const d = dayHeading(m.created_at)}
          <h3 class="day"><span>{d.day}{#if d.rel}<span class="rel">{` · ${d.rel}`}</span>{/if}</span></h3>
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
    box-shadow: -6px 0 18px rgb(0 0 0 / 0.28);
  }
  /* Header: the thread's tone and title, what it holds, its bell, close. */
  header {
    display: flex;
    align-items: center;
    gap: 6px;
    /* The channel's header height, so that their borders line up. */
    min-height: 77px;
    padding: 0 8px 0 16px;
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  .titles {
    min-width: 0;
    flex: 1;
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  h2 .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tone {
    display: inline-flex;
    flex: none;
    color: var(--tone, var(--text-muted));
  }
  h2[data-tone="error"] {
    --tone: var(--tone-error);
  }
  h2[data-tone="warning"] {
    --tone: var(--tone-warning);
  }
  h2[data-tone="success"] {
    --tone: var(--tone-success);
  }
  h2[data-tone="info"] {
    --tone: var(--tone-info);
  }
  .titles p {
    margin: 0;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .mode,
  .close {
    flex: none;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 8px;
    color: var(--text-muted);
    transition:
      background-color var(--dur-fast) ease-out,
      color var(--dur-fast) ease-out;
  }
  .mode:hover,
  .close:hover {
    color: var(--text);
    background: var(--bg-hover);
  }
  .mode.on {
    color: var(--text);
  }
  .back {
    display: none;
    place-items: center;
    flex: none;
    width: 44px;
    height: 44px;
    border-radius: 10px;
    color: var(--text);
  }
  /* The messages, narrow: the time at the end of their title's line. */
  .list {
    flex: 1;
    overflow-y: auto;
    container-type: inline-size;
    padding: 8px 16px 24px;
  }
  .hint {
    color: var(--text-muted);
    margin: 14px 0;
  }
  /* A day: its name and a hairline, in line with the messages' text. The
     rail's line goes on through it. A wide panel lays the messages out as
     the channel does: 56 px of time, then the rail (its centre: 74 px) and
     the text (at 116 px). A narrow one, the rail's centre at 13 px and the
     text at 34 px. */
  .day {
    position: relative;
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0;
    padding: 14px 0 10px 116px;
    font-size: 0.8125rem;
    line-height: 1.25rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  /* As in the channel: the day stands out, "today" stays quiet. */
  .rel {
    font-weight: 400;
    color: var(--text-muted);
  }
  .day::after {
    content: "";
    flex: 1;
    height: 1px;
    background: var(--border);
  }
  .list :global(.message ~ .day)::before {
    content: "";
    position: absolute;
    top: 0;
    bottom: 0;
    left: 73px;
    width: 2px;
    background: var(--border);
  }
  @container (max-width: 560px) {
    .day {
      padding-left: 34px;
    }
    .list :global(.message ~ .day)::before {
      left: 12px;
    }
  }
  @media (max-width: 760px) {
    .thread-panel {
      border-left: none;
      box-shadow: none;
    }
    header {
      min-height: 64px;
      padding: 0 4px;
      gap: 2px;
      background: var(--bg-side);
    }
    .titles {
      padding-left: 2px;
    }
    .back {
      display: grid;
    }
    .close {
      display: none;
    }
    .mode {
      width: 44px;
      height: 44px;
      border-radius: 10px;
      color: var(--text);
    }
    .since {
      display: none;
    }
    .list {
      padding: 4px 12px 20px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .mode,
    .close {
      transition: none;
    }
  }
</style>
