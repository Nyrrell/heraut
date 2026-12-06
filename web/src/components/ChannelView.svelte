<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import { app } from "../lib/app.svelte";
  import { effectiveMode, threads } from "../lib/model";
  import { channelColor, dayHeading, sameDay } from "../lib/format";
  import IconGlyph from "./IconGlyph.svelte";
  import EmptyState from "./EmptyState.svelte";
  import type { ChannelState } from "../lib/types";
  import { t, tParts } from "../lib/i18n.svelte";
  import Icon from "./Icon.svelte";
  import MessageItem from "./MessageItem.svelte";
  import ThreadPanel from "./ThreadPanel.svelte";
  import ThreadSummary from "./ThreadSummary.svelte";
  import DateRail from "./DateRail.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import { home } from "../lib/home.svelte";
  import { api } from "../lib/api";
  import { modeLabel, MODES } from "../lib/settings";
  import type { Mode } from "../lib/types";
  import { channelPath, threadPath } from "../lib/router";

  let { channel }: { channel: ChannelState } = $props();

  let scroller: HTMLDivElement | undefined = $state();
  let atBottom = $state(true);
  let visible = $state(document.visibilityState === "visible" && document.hasFocus());

  const cm = $derived(app.state.messages[channel.id]);
  // Superseded messages (same thread) are folded under the latest one.
  const items = $derived(cm ? threads(cm.messages) : []);
  const mode = $derived(effectiveMode(app.state, channel));
  const category = $derived(app.state.categories.find((c) => c.id === channel.category_id));
  // The channel's open problems, as counted on the home page.
  const problems = $derived(
    home.data?.problems.filter((p) => !p.resolved && p.message.channel_id === channel.id).length ?? 0,
  );

  // The bell: this device's mode for the channel ("" = its default).
  const MODE_ICON = { normal: "bell", silent: "bellMinus", mute: "bellOff" } as const;
  const own = $derived(app.state.settings[String(channel.id)]);
  const modeName = $derived(modeLabel(mode).toLowerCase());
  let modeMenu = $state<{ x: number; y: number } | null>(null);
  function openModeMenu(e: MouseEvent): void {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    modeMenu = { x: r.right - 220, y: r.bottom + 4 };
  }
  const modeItems = $derived<MenuItem[]>([
    {
      label: t("notifications.default", { mode: modeLabel(channel.default_mode) }),
      icon: MODE_ICON[channel.default_mode],
      checked: own === undefined,
      action: () => void setMode(null),
    },
    ...MODES.map((m) => ({ label: modeLabel(m), icon: MODE_ICON[m], checked: own === m, action: () => void setMode(m) })),
  ]);
  async function setMode(m: Mode | null): Promise<void> {
    const id = app.state.device?.id;
    if (!id) return;
    try {
      // The settings.updated event brings the new state.
      await api.setChannelSettings(id, { [channel.id]: m });
    } catch (e) {
      app.failed(e);
    }
  }

  // The search field: it opens the search on this channel, with what was typed.
  function searchKey(e: KeyboardEvent): void {
    if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      app.openSearch(true, e.key);
    }
  }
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
      <div class="titles">
        <h1>{channel.name}</h1>
        {#if category}<span class="cat">{category.name}</span>{/if}
      </div>
      {#if problems > 0}<span class="problems wide-only">{t("channel.problems", { count: problems })}</span>{/if}
      <!-- Looks like a field; opens the search on this channel. -->
      <button
        class="search-field"
        onclick={() => app.openSearch(true)}
        onkeydown={searchKey}
        aria-label={t("channel.search", { name: channel.name })}
      >
        <Icon name="search" size={16} /><span>{t("channel.searchHere")}</span>
      </button>
      <button
        class="hbtn search-btn"
        onclick={() => app.openSearch(true)}
        aria-label={t("channel.search", { name: channel.name })}
        title={t("channel.searchHere")}
      >
        <Icon name="search" />
      </button>
      <button
        class="hbtn"
        class:on={mode !== "normal"}
        onclick={openModeMenu}
        aria-haspopup="menu"
        aria-label={t("channel.notifications", { mode: modeName })}
        title={t("channel.notifications", { mode: modeName })}
      >
        <Icon name={MODE_ICON[mode]} />
      </button>
    </header>
    {#if problems > 0}<div class="problems-row"><span class="problems">{t("channel.problems", { count: problems })}</span></div>{/if}

    <div class="scroll-area">
    <div class="scroller" bind:this={scroller} onscroll={onScroll}>
      {#if !cm && (app.link === "offline" || (app.link !== "live" && app.unreached[channel.id]))}
        <!-- Never loaded, and no network to load it: as an empty channel. -->
        <EmptyState title={t("offline.notLoaded")}>
          {#snippet icon()}<span style:color={channelColor(channel.color)}><IconGlyph icon={channel.icon} fallback="#" /></span>{/snippet}
          {#snippet hint()}{t("offline.channel")}{/snippet}
        </EmptyState>
      {:else if !cm}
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
            {@const d = dayHeading(m.created_at)}
            <h2 class="day">{d.day}{#if d.rel}<span class="rel">{` · ${d.rel}`}</span>{/if}</h2>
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
          {@const [before, after] = tParts("channel.empty.hint", "slug")}
          <EmptyState title={t("channel.empty")}>
            {#snippet icon()}<span style:color={channelColor(channel.color)}><IconGlyph icon={channel.icon} fallback="#" /></span>{/snippet}
            {#snippet hint()}{before}<code>{channel.slug}</code>{after}{/snippet}
          </EmptyState>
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

{#if modeMenu}
  <ContextMenu {...modeMenu} items={modeItems} close={() => (modeMenu = null)} />
{/if}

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
  /* The channel's header: its name in large type, its category, its open
     problems, the search field and the bell. Narrow: a magnifier instead
     of the field, then no category. */
  .column {
    container-type: inline-size;
  }
  /* The width of the messages' column: 900 px, growing with the window
     past 2570 px up to 1200 px (ultrawide). The window decides, not the
     channel's room: opening a thread does not narrow the column. */
  .scroller {
    --col: clamp(900px, 35vw, 1200px);
  }
  header {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 22px 32px 18px;
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  .titles {
    display: flex;
    align-items: baseline;
    gap: 14px;
    min-width: 0;
  }
  .cat {
    flex: none;
    color: var(--text-muted);
    white-space: nowrap;
  }
  .problems {
    flex: none;
    padding: 0 10px;
    border-radius: 6px;
    background: color-mix(in srgb, var(--tone-error) 14%, var(--bg));
    color: var(--tone-error);
    line-height: 1.5rem;
    white-space: nowrap;
  }
  .problems-row {
    display: none;
  }
  .search-field {
    margin-left: auto;
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    width: 220px;
    height: 36px;
    padding: 0 12px;
    border: 1px solid var(--field-border);
    border-radius: 8px;
    background: var(--bg-raised);
    color: var(--text-muted);
    cursor: text;
  }
  .search-field:hover {
    color: var(--text);
  }
  .hbtn {
    flex: none;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 8px;
    background: var(--bg-raised);
    color: var(--text);
    transition: background-color var(--dur-fast) ease-out;
  }
  .hbtn:hover {
    background: var(--bg-over);
  }
  .search-btn {
    display: none;
    margin-left: auto;
  }
  @container (max-width: 760px) {
    .search-field {
      display: none;
    }
    .search-btn {
      display: grid;
    }
  }
  @container (max-width: 520px) {
    .cat {
      display: none;
    }
  }
  /* As on the home page: a chevron in a 44px touch target. */
  .back {
    display: none;
    place-items: center;
    width: 44px;
    height: 44px;
    color: var(--text);
  }
  h1 {
    margin: 0;
    min-width: 0;
    font-size: 1.75rem;
    line-height: 2.125rem;
    font-weight: 700;
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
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
  /* The messages: a column of readable width, centred, the rail's line
     linking them. */
  .scroller {
    container-type: inline-size;
    /* The padding centres the column, so that the scrollbar stays at the
       edge of the window. */
    padding: 22px max(32px, calc((100% - var(--col)) / 2)) 24px;
  }
  .scroller > :global(*) {
    max-width: var(--col);
  }
  .hint {
    color: var(--text-muted);
    margin: 0 0 22px 92px;
  }
  /* After the first message, the rail's line goes on through the days and
     the "new" line (its centre: 56 px of time, half of 36). */
  .scroller :global(.message ~ .day),
  .scroller :global(.message ~ .unread-line) {
    position: relative;
  }
  .scroller :global(.message ~ .day)::after {
    content: "";
    position: absolute;
    top: -8px;
    bottom: -14px;
    left: -19px;
    width: 2px;
    background: var(--border);
  }
  .scroller :global(.message ~ .unread-line)::after {
    content: "";
    position: absolute;
    top: 0;
    bottom: -14px;
    left: 17px;
    width: 2px;
    background: var(--border);
  }
  .day {
    margin: 8px 0 14px 92px;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .rel {
    font-weight: 400;
    color: var(--text-muted);
  }
  /* "New": a line in the unread colour, from the rail on, over it; the
     word on the messages' edge, as a day's heading. */
  .unread-line {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0 0 14px 56px;
    color: var(--unread-line);
    font-size: 0.75rem;
    line-height: 1rem;
    font-weight: 550;
  }
  .unread-line::before,
  .unread-line span::after {
    content: "";
    height: 1px;
    background: var(--unread-line);
  }
  .unread-line::before {
    position: relative;
    z-index: 1;
    flex: none;
    width: 34px;
  }
  .unread-line span {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .unread-line span::after {
    flex: 1;
  }
  @container (max-width: 560px) {
    .hint,
    .day {
      margin-left: 34px;
    }
    .unread-line {
      margin-left: 0;
    }
    .unread-line::before {
      width: 24px;
    }
    .scroller :global(.message ~ .day)::after {
      left: -22px;
    }
    .scroller :global(.message ~ .unread-line)::after {
      left: 12px;
    }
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
    }
    /* A bar of buttons of a finger's size; the name over its category,
       the open problems on a line under the bar. */
    header {
      gap: 2px;
      height: 60px;
      padding: 0 4px;
      background: var(--bg-side);
      border-bottom: 0;
    }
    .titles {
      flex: 1;
      flex-direction: column;
      align-items: stretch;
      gap: 0;
      padding-left: 4px;
    }
    h1 {
      font-size: 1rem;
      line-height: 1.375rem;
    }
    .cat {
      display: block;
      font-size: 0.75rem;
      line-height: 1rem;
    }
    .wide-only {
      display: none;
    }
    .problems-row {
      display: flex;
      padding: 12px 12px 0;
    }
    .scroller {
      padding: 14px 12px 24px;
    }
    .hbtn {
      width: 44px;
      height: 44px;
      border-radius: 10px;
      background: transparent;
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
