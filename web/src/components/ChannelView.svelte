<script lang="ts">
  import IconGlyph from "./IconGlyph.svelte";
  import { onDestroy, onMount, tick } from "svelte";
  import { app } from "../lib/app.svelte";
  import { effectiveMode, threads } from "../lib/model";
  import { cssColor, dayLabel, sameDay } from "../lib/format";
  import type { ChannelState } from "../lib/types";
  import { t, tParts } from "../lib/i18n.svelte";
  import Icon from "./Icon.svelte";
  import MessageItem from "./MessageItem.svelte";
  import ThreadPanel from "./ThreadPanel.svelte";
  import ThreadSummary from "./ThreadSummary.svelte";
  import DateRail from "./DateRail.svelte";
  import { channelPath, threadPath } from "../lib/router";

  let { channel }: { channel: ChannelState } = $props();

  let scroller: HTMLDivElement | undefined = $state();
  let atBottom = $state(true);
  let visible = $state(document.visibilityState === "visible" && document.hasFocus());

  const cm = $derived(app.state.messages[channel.id]);
  // Superseded messages (same thread) are folded under the latest one.
  const items = $derived(cm ? threads(cm.messages) : []);
  const mode = $derived(effectiveMode(app.state, channel));
  // The "new messages" line stays where it was when the channel opened, or
  // moves to a message marked as unread.
  // svelte-ignore state_referenced_locally
  const openedAfter = channel.last_read_id;
  const held = $derived(app.unreadHold?.channel === channel.id);
  const firstUnreadAfter = $derived(held ? app.unreadHold!.after : openedAfter);
  // Leaving the channel ends the hold: it is read again next time.
  onDestroy(() => {
    if (app.unreadHold?.channel === channel.id) app.unreadHold = null;
  });

  const BOTTOM_SLACK = 48;

  // pinned: the view keeps to the bottom as the content grows (images
  // loading, new messages). Only the reader lets go of it (wheel, keys,
  // finger) or a move elsewhere (a link, the date scroller, the first
  // unread): a measure alone does not, as an image may grow the content
  // between a move to the bottom and its scroll event (Firefox, a page
  // of images loading together).
  let pinned = true;
  let userAt = 0;
  const USER_WINDOW = 800;
  function nearBottom(): boolean {
    return !!scroller && scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < BOTTOM_SLACK;
  }
  $effect(() => {
    const el = scroller;
    if (!el) return;
    const input = () => (userAt = Date.now());
    const key = (e: KeyboardEvent) => {
      if (["ArrowUp", "PageUp", "Home", " "].includes(e.key)) input();
    };
    el.addEventListener("wheel", input, { passive: true });
    el.addEventListener("touchmove", input, { passive: true });
    el.addEventListener("pointerdown", input);
    window.addEventListener("keydown", key);
    return () => {
      el.removeEventListener("wheel", input);
      el.removeEventListener("touchmove", input);
      el.removeEventListener("pointerdown", input);
      window.removeEventListener("keydown", key);
    };
  });

  function onScroll() {
    if (!scroller) return;
    atBottom = nearBottom();
    if (atBottom) pinned = true;
    else if (Date.now() - userAt < USER_WINDOW) pinned = false;
    if (scroller.scrollTop < 200 && cm?.more) void older();
    // A window around an old message: go on towards the latest ones.
    if (atBottom && cm?.newer) void app.loadNewer(channel.id);
  }

  // older keeps the visible messages in place while the page above loads.
  async function older() {
    if (!scroller) return;
    const before = scroller.scrollHeight - scroller.scrollTop;
    await app.loadOlder(channel.id);
    await tick();
    scroller.scrollTop = scroller.scrollHeight - before;
  }

  function toBottom() {
    if (!scroller) return;
    scroller.scrollTop = scroller.scrollHeight;
    pinned = true;
  }

  // The jump button: from a window around an old message, back to the latest.
  async function jump() {
    if (cm?.newer) {
      await app.backToLatest(channel.id);
      await tick();
    }
    toBottom();
  }

  // The date scroller: to the first message of a day (or the first shown
  // after it, the earlier ones of a thread being folded), loaded around it
  // when it is not, with its day's line at the top.
  async function jumpTo(id: number | null) {
    if (!scroller) return;
    if (id === null) return jump();
    // Away from the bottom: what loads meanwhile must not pull it back.
    pinned = false;
    if (!cm?.messages.some((m) => m.id === id)) {
      await app.reveal(channel.id, id);
      await tick();
    }
    if (!scroller) return;
    const el = [...scroller.querySelectorAll<HTMLElement>("article.message")].find((e) => Number(e.id.slice(1)) >= id);
    if (!el) return;
    let top: HTMLElement = el;
    for (let p = el.previousElementSibling; p && !p.matches("article"); p = p.previousElementSibling) {
      if (p instanceof HTMLElement && p.matches(".day, .unread-line")) top = p;
    }
    scroller.scrollTop += top.getBoundingClientRect().top - scroller.getBoundingClientRect().top - 4;
    pinned = nearBottom();
    onScroll();
  }

  // A link to a message that is not loaded (search result, old link):
  // load the messages around it.
  const revealed = new Set<number>();
  $effect(() => {
    const id = app.route.message;
    if (!cm || !id || revealed.has(id) || cm.messages.some((m) => m.id === id)) return;
    revealed.add(id);
    void app.reveal(channel.id, id);
  });

  // A link to an earlier message of a thread, folded in the channel (an
  // old notification): open the thread on it.
  $effect(() => {
    const id = app.route.message;
    const m = id ? cm?.messages.find((x) => x.id === id) : undefined;
    if (m?.superseded_by !== undefined) app.replace(threadPath(channel.slug, m.id));
  });

  // First page: start at the first unread message, else at the bottom.
  let placed = false;
  $effect(() => {
    if (!cm || placed || !scroller) return;
    placed = true;
    void tick().then(() => {
      const line = scroller?.querySelector<HTMLElement>("[data-unread-line]");
      if (line && scroller) {
        scroller.scrollTop = Math.max(0, line.offsetTop - 80);
        pinned = nearBottom();
      } else toBottom();
      focusMessage();
      onScroll();
    });
  });

  // A message link (/c/<slug>/m/<id>, from a notification): show it, once
  // loaded (it may arrive through the stream just after the click).
  let focused = 0;
  function focusMessage(): void {
    const id = app.route.message;
    if (!id || id === focused || !scroller) return;
    const el = scroller.querySelector<HTMLElement>(`#m${id}`);
    if (!el) return;
    focused = id;
    el.scrollIntoView({ block: "center" });
    pinned = nearBottom();
    el.classList.add("focus");
    setTimeout(() => el.classList.remove("focus"), 2500);
  }
  $effect(() => {
    void app.route.message;
    void cm?.messages.length;
    if (placed) void tick().then(focusMessage);
  });

  // New message while at the bottom: follow it (not in a window, where
  // the messages added below are a page loaded on purpose).
  $effect(() => {
    void cm?.messages.length;
    if (placed && pinned && !cm?.newer) void tick().then(toBottom);
  });

  // Stay at the bottom while the content grows under it: images load
  // after the first placement (lazily, with no size known before), and the
  // view itself changes size (browser bars, keyboard, thread panel).
  $effect(() => {
    const el = scroller;
    if (!el) return;
    const stick = () => {
      if (placed && pinned && !cm?.newer) toBottom();
    };
    // load and error do not bubble: caught on the way down.
    el.addEventListener("load", stick, true);
    el.addEventListener("error", stick, true);
    const ro = new ResizeObserver(stick);
    ro.observe(el);
    return () => {
      el.removeEventListener("load", stick, true);
      el.removeEventListener("error", stick, true);
      ro.disconnect();
    };
  });

  // Seen = loaded, scrolled to the bottom, window visible and focused.
  $effect(() => {
    if (cm && !cm.newer && atBottom && visible && !held && channel.last_message_id > channel.last_read_id)
      void app.markRead(channel);
  });

  // On a computer, a click in the channel closes its thread, unless it is
  // on something clickable or ends a text selection.
  function closeThread(e: MouseEvent): void {
    if (!app.route.thread || e.button !== 0 || matchMedia("(max-width: 760px)").matches) return;
    const target = e.target as Element;
    if (target.closest("a, button, input, textarea, select, summary, label, [role='toolbar'], [role='dialog']")) return;
    if (getSelection()?.toString()) return;
    app.navigate(channelPath(channel.slug));
  }

  onMount(() => {
    const update = () => (visible = document.visibilityState === "visible" && document.hasFocus());
    window.addEventListener("focus", update);
    window.addEventListener("blur", update);
    document.addEventListener("visibilitychange", update);
    return () => {
      window.removeEventListener("focus", update);
      window.removeEventListener("blur", update);
      document.removeEventListener("visibilitychange", update);
    };
  });
</script>

<section class="channel-view" class:has-thread={!!app.route.thread} aria-label={channel.name}>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions (Escape closes it too) -->
  <div class="column" onclick={closeThread}>
    <header>
      <button class="back" onclick={() => app.go(null)} aria-label={t("settings.back")}><Icon name="back" size={22} /></button>
      <span class="icon" style:color={cssColor(channel.color, "var(--text-faint)")}><IconGlyph icon={channel.icon} fallback="#" /></span>
      <h1>{channel.name}</h1>
      {#if mode !== "normal"}
        <span class="mode">{t(mode === "silent" ? "channel.mode.silent" : "channel.mode.mute")}</span>
      {/if}
      <button class="search" onclick={() => (app.searchOpen = true)} aria-label={t("sidebar.search")} title={t("sidebar.search.title")}>
        <Icon name="search" />
      </button>
    </header>

    <div class="scroll-area">
    <div class="scroller" bind:this={scroller} onscroll={onScroll}>
      {#if !cm}
        <p class="hint">{t("common.loading")}</p>
      {:else}
        {#if cm.more}
          <p class="hint">{t("channel.loadingOlder")}</p>
        {:else}
          {@const [before, after] = tParts("channel.start", "name")}
          <p class="hint start">{before}<strong>{channel.name}</strong>{after}</p>
        {/if}
        {#each items as item, i (item.message.id)}
          {@const m = item.message}
          {@const prev = items[i - 1]?.message}
          {#if !prev || !sameDay(prev.created_at, m.created_at)}
            <div class="day"><span>{dayLabel(m.created_at)}</span></div>
          {/if}
          {#if m.id > firstUnreadAfter && (!prev || prev.id <= firstUnreadAfter)}
            <div class="unread-line" data-unread-line><span>{t("channel.newLine")}</span></div>
          {/if}
          {#if item.earlier.length > 0}
            <MessageItem message={m}>
              {#snippet footer()}
                <ThreadSummary slug={channel.slug} latest={m} earlier={item.earlier} />
              {/snippet}
            </MessageItem>
          {:else}
            <MessageItem message={m} />
          {/if}
        {/each}
        {#if cm.messages.length === 0}
          <p class="hint">{t("channel.empty")}</p>
        {/if}
        {#if cm.newer}
          <p class="hint">{t("channel.loadingNewer")}</p>
        {/if}
      {/if}
    </div>
    <DateRail
      channelId={channel.id}
      version="{channel.last_message_id}:{cm?.messages.length ?? 0}"
      {scroller}
      atBottom={atBottom && !cm?.newer}
      jump={jumpTo}
    />
    </div>

    {#if !atBottom || cm?.newer}
      <button class="jump" onclick={jump}>
        {channel.unread > 0 ? t("channel.jumpNew", { count: channel.unread }) : t("channel.latest")} ↓
      </button>
    {/if}
  </div>
  {#if app.route.thread}
    <ThreadPanel {channel} id={app.route.thread} />
  {/if}
</section>

<style>
  /* The channel, and the open thread beside it (over it on a phone). */
  .channel-view {
    position: relative;
    overflow: hidden; /* the thread panel slides in from the right edge */
    display: grid;
    /* Always two columns, the thread's empty without one: so its width can
       go from one to the other smoothly. */
    grid-template-columns: minmax(0, 1fr) 0px;
    grid-template-rows: minmax(0, 1fr);
    height: 100%;
    /* Desktop thread: half the view, at least 420px (unless that leaves
       the channel under 40%), at most 760px. */
    --thread-width: min(760px, max(420px, 50%), 60%);
  }
  .channel-view.has-thread {
    grid-template-columns: minmax(0, 1fr) var(--thread-width);
  }
  /* The thread's column opens and closes smoothly, as the panel slides in
     and out (ThreadPanel); the panel lies over it at its full width, so
     that its text does not reflow meanwhile. */
  @media (min-width: 761px) {
    .channel-view {
      transition: grid-template-columns 200ms ease-out;
    }
    .channel-view > :global(.thread-panel) {
      position: absolute;
      top: 0;
      right: 0;
      bottom: 0;
      width: var(--thread-width);
    }
  }
  .column {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: 48px;
    padding: 0 1rem;
    border-bottom: 1px solid var(--bg-deep);
    flex: none;
  }
  .search {
    margin-left: auto;
    display: flex;
    padding: 0.35rem;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .search:hover {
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
  .icon {
    font-weight: 700;
  }
  h1 {
    margin: 0;
    font-size: 1rem;
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mode {
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  /* No line between a separator (day, "new") and the message under it. */
  .scroller :global(.day + .message),
  .scroller :global(.unread-line + .message),
  .scroller :global(.hint + .message) {
    border-top-color: transparent;
  }
  /* The messages, and the date scroller beside them. */
  .scroll-area {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
  }
  /* On a computer, the date scroller replaces the scrollbar. */
  .scroll-area:has(:global(.rail.shown:not(.touch))) .scroller {
    scrollbar-width: none;
  }
  .column:has(:global(.rail.shown:not(.touch))) .jump {
    right: calc(58px + 1rem);
  }
  .scroller {
    flex: 1;
    min-width: 0;
    overflow-y: auto;
    overflow-anchor: none;
  }
  /* The space under the last message is its own: a tinted message keeps
     its colour down to the bottom edge. */
  .scroller > :global(article.message:last-of-type) {
    padding-bottom: 1.4rem;
  }
  .hint {
    color: var(--text-muted);
    padding: 1rem;
    margin: 0;
  }
  .hint.start {
    padding-top: 2rem;
  }
  .day,
  .unread-line {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin: 1rem 1rem 0.25rem;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--text-muted);
  }
  .day::before,
  .day::after,
  .unread-line::after {
    content: "";
    flex: 1;
    height: 1px;
    background: var(--border);
  }
  .unread-line {
    color: var(--unread-line);
    margin-top: 0.25rem;
  }
  .unread-line::after {
    background: var(--unread-line);
    order: -1;
  }
  .jump {
    position: absolute;
    right: 1rem;
    bottom: 1rem;
    padding: 0.4rem 0.8rem;
    border-radius: 999px;
    background: var(--accent);
    color: var(--accent-text);
    font-size: 0.85rem;
    font-weight: 600;
    box-shadow: 0 2px 8px rgb(0 0 0 / 0.3);
  }
  @media (max-width: 760px) {
    .back {
      display: grid;
      /* Its 44px box starts near the edge, as on the home page. */
      margin-left: -0.75rem;
    }
    .channel-view.has-thread {
      grid-template-columns: minmax(0, 1fr);
    }
    /* Over the channel, which keeps its scroll position underneath. */
    .channel-view > :global(.thread-panel) {
      position: absolute;
      inset: 0;
      z-index: 2;
    }
  }
</style>
