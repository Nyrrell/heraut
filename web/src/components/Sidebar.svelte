<script lang="ts">
  import IconGlyph from "./IconGlyph.svelte";
  import { app } from "../lib/app.svelte";
  import { effectiveMode, groups, levelLabel, totalUnread } from "../lib/model";
  import { t } from "../lib/i18n.svelte";
  import { cssColor } from "../lib/format";
  import { channelPath, HOME_PATH, settingsPath } from "../lib/router";
  import { home } from "../lib/home.svelte";
  import { severity } from "../lib/home";
  import { channelById } from "../lib/model";
  import type { Category, ChannelState } from "../lib/types";
  import { inApp } from "../lib/native";
  import Icon from "./Icon.svelte";
  import { PHONE, swipe } from "../lib/swipe";
  import {
    arrange,
    placeTop,
    placementKey,
    topLevel,
    topUnchanged,
    unchanged,
    type Placement,
  } from "../lib/arrange";
  import { api } from "../lib/api";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import MenuDialog, { type MenuDialogKind } from "./MenuDialog.svelte";

  const list = $derived(groups(app.state));
  const unread = $derived(totalUnread(app.state));
  // Folded categories, remembered on this device (unavailable storage, as
  // in a private window: folded for this tab only).
  const FOLDED = "heraut.folded";
  let collapsed = $state<Record<number, boolean>>(readFolded());
  function readFolded(): Record<number, boolean> {
    try {
      const ids: unknown = JSON.parse(localStorage.getItem(FOLDED) ?? "[]");
      return Array.isArray(ids) ? Object.fromEntries(ids.filter(Number.isInteger).map((id) => [id, true])) : {};
    } catch {
      return {};
    }
  }
  $effect(() => {
    const ids = Object.keys(collapsed).filter((id) => collapsed[Number(id)]).map(Number);
    try {
      localStorage.setItem(FOLDED, JSON.stringify(ids));
    } catch {
      // not remembered
    }
  });
  let confirmLogout = $state(false);

  function select(e: MouseEvent, ch: ChannelState) {
    if (dropped) {
      // The click that ends a drag with the mouse.
      e.preventDefault();
      dropped = false;
      return;
    }
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return; // new tab
    e.preventDefault();
    app.go(ch.slug);
  }

  // --- moving a channel or a category: drag it (mouse), or hold it then
  // drag (touch). Held then released without moving (touch), it opens its
  // menu instead, like a right click. ---

  const HOLD = 450; // ms before a touch picks the channel up
  const SLOP = 6; // px a pointer moves before it is a drag, or a scroll
  const GAP = 16; // px: the space above a category's title

  let channelsEl: HTMLDivElement | undefined = $state();
  // What is being moved (a channel, or a category with its channels),
  // where the pointer is, and where it would land: drop for a channel
  // (into a category, or at the top level among the categories and the
  // channels without one), catDrop (an index in the top level) for a
  // category. row and after place the line on a channel's row; cat, above
  // a category's title; end, in the zone after the list.
  type Item = { ch: ChannelState; cat?: undefined } | { cat: Category; ch?: undefined };
  type Drop =
    | { top: false; category: number; index: number; row?: number; after?: boolean }
    | { top: true; index: number; row?: number; after?: boolean; cat?: number; end?: boolean };
  let drag = $state<(Item & { x: number; y: number }) | null>(null);
  let drop = $state<Drop | null>(null);
  let catDrop = $state<number | null>(null);
  let pending: (Item & { x: number; y: number; touch: boolean; timer?: ReturnType<typeof setTimeout> }) | null = null;
  // The item held by a finger, not yet moved (highlighted).
  let held = $state<Item | null>(null);
  let dropped = false;
  let arrangeError = $state("");

  // The top level, and the key of the row a category would land before.
  const top = $derived(topLevel(list));
  const topIndex = (p: Placement) => top.findIndex((t) => placementKey(t) === placementKey(p));
  const catBefore = $derived(catDrop !== null && catDrop < top.length ? placementKey(top[catDrop]) : null);
  // Category names line up: with an icon slot for all once one has an icon.
  const catIcons = $derived(app.state.categories.some((c) => !!c.icon));

  function begin(): void {
    if (!pending) return;
    drag = pending.ch ? { ch: pending.ch, x: pending.x, y: pending.y } : { cat: pending.cat, x: pending.x, y: pending.y };
    held = null;
    pending.timer = undefined;
    target(drag.x, drag.y);
  }

  // A finger held long enough: the item is picked up, for a move or its menu.
  function hold(): void {
    if (!pending) return;
    pending.timer = undefined;
    held = pending.ch ? { ch: pending.ch } : { cat: pending.cat };
    navigator.vibrate?.(15);
  }

  // target finds where the channel, or the category, would land under the
  // pointer.
  function target(x: number, y: number): void {
    edgeScroll(y);
    if (drag?.cat) {
      // Before the first top-level row (a category's title, or a channel
      // without a category) whose middle is below the pointer.
      const rows = channelsEl?.querySelectorAll<HTMLElement>("[data-top]") ?? [];
      let i = 0;
      for (const h of rows) {
        const r = h.getBoundingClientRect();
        if (y > r.top + r.height / 2) i++;
      }
      catDrop = i;
      return;
    }
    let el = document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-drop-ch], [data-drop-cat], [data-drop-end]");
    let lower = false;
    if (el) {
      const r = el.getBoundingClientRect();
      lower = y > r.top + r.height / 2;
    } else {
      // In the gap above a category's title (or a channel without a
      // category after one): just above it.
      el = document.elementFromPoint(x, y + GAP)?.closest<HTMLElement>("[data-top]");
    }
    if (!el) {
      drop = null;
      return;
    }
    if (el.dataset.dropEnd !== undefined) {
      drop = { top: true, index: top.length, end: true };
    } else if (el.dataset.dropCh) {
      const row = Number(el.dataset.dropCh);
      if (el.dataset.cat) {
        drop = { top: false, category: Number(el.dataset.cat), index: Number(el.dataset.index) + (lower ? 1 : 0), row, after: lower };
      } else {
        drop = { top: true, index: topIndex({ channel: row }) + (lower ? 1 : 0), row, after: lower };
      }
    } else {
      // A category's title: its upper half, just above it out of any
      // category; its lower half, at the end of it.
      const id = Number(el.dataset.dropCat);
      if (lower) {
        const g = list.find((g) => g.category?.id === id);
        drop = { top: false, category: id, index: g?.channels.length ?? 0 };
      } else {
        drop = { top: true, index: topIndex({ category: id }), cat: id };
      }
    }
  }

  // Near the top or the bottom of the list: scroll it.
  function edgeScroll(y: number): void {
    if (channelsEl) {
      const r = channelsEl.getBoundingClientRect();
      if (y < r.top + 40) channelsEl.scrollTop -= 12;
      else if (y > r.bottom - 40) channelsEl.scrollTop += 12;
    }
  }

  function moveTo(x: number, y: number): boolean {
    if (drag) {
      drag.x = x;
      drag.y = y;
      target(x, y);
      return true;
    }
    if (pending && Math.hypot(x - pending.x, y - pending.y) > SLOP) {
      if (pending.touch && !held) stop(); // a scroll, or a swipe
      else begin();
      return !!drag;
    }
    return !!held; // held still: no scroll either
  }

  function finish(): void {
    const d = drag;
    const at = drop;
    const catAt = catDrop;
    stop();
    if (!d) return;
    dropped = true;
    if (d.cat) {
      if (catAt === null) return;
      const items = placeTop(list, { category: d.cat.id }, catAt);
      if (!topUnchanged(list, items)) api.arrange(items).catch(failed);
      return;
    }
    if (!at) return;
    if (at.top) {
      const items = placeTop(list, { channel: d.ch.id }, at.index);
      if (!topUnchanged(list, items)) api.arrange(items).catch(failed);
      return;
    }
    const ids = arrange(list, d.ch.id, at.category, at.index);
    if (!unchanged(list, at.category, ids)) api.arrangeChannels(at.category, ids).catch(failed);
  }

  function failed(e: unknown): void {
    arrangeError = app.failed(e);
    setTimeout(() => (arrangeError = ""), 5000);
  }

  function stop(): void {
    if (pending?.timer) clearTimeout(pending.timer);
    pending = null;
    held = null;
    drag = null;
    drop = null;
    catDrop = null;
    window.removeEventListener("pointermove", onPointerMove);
    window.removeEventListener("pointerup", onPointerUp);
    window.removeEventListener("touchmove", onTouchMove);
    window.removeEventListener("touchend", onTouchEnd);
    window.removeEventListener("touchcancel", stop);
  }

  function onPointerDown(e: PointerEvent, item: Item): void {
    dropped = false; // every click starts with a pointerdown
    if (e.pointerType !== "mouse" || e.button !== 0) return;
    pending = { ...item, x: e.clientX, y: e.clientY, touch: false };
    window.addEventListener("pointermove", onPointerMove);
    window.addEventListener("pointerup", onPointerUp);
  }
  function onPointerMove(e: PointerEvent): void {
    moveTo(e.clientX, e.clientY);
  }
  function onPointerUp(): void {
    if (drag) finish();
    else stop();
  }

  function onTouchStart(e: TouchEvent, item: Item): void {
    if (e.touches.length !== 1) return;
    const t = e.touches[0];
    pending = { ...item, x: t.clientX, y: t.clientY, touch: true };
    pending.timer = setTimeout(hold, HOLD);
    window.addEventListener("touchmove", onTouchMove, { passive: false });
    window.addEventListener("touchend", onTouchEnd);
    window.addEventListener("touchcancel", stop);
  }
  function onTouchMove(e: TouchEvent): void {
    const t = e.touches[0];
    if (moveTo(t.clientX, t.clientY)) e.preventDefault(); // no scroll while moving
  }
  function onTouchEnd(e: TouchEvent): void {
    if (drag) {
      e.preventDefault(); // no click on the channel under the finger
      finish();
    } else if (held) {
      e.preventDefault();
      const item = held;
      stop();
      menu = item.ch
        ? { x: 0, y: 0, sheet: true, title: item.ch.name, items: channelMenu(item.ch) }
        : { x: 0, y: 0, sheet: true, title: item.cat.name, items: categoryMenu(item.cat) };
    } else stop();
  }

  // --- right-click menus (mouse), and the dialogs they open ---

  let menu = $state<{ x: number; y: number; items: MenuItem[]; sheet?: boolean; title?: string } | null>(null);
  let dialog = $state<MenuDialogKind | null>(null);

  function openMenu(e: MouseEvent, items: MenuItem[], title = t("sidebar.channels")): void {
    e.stopPropagation();
    // A long press (touch) is handled by the touch events: no system menu.
    if (pending?.touch || drag) {
      e.preventDefault();
      return;
    }
    e.preventDefault();
    // Touch, in the empty space (Android sends contextmenu on a long press).
    if (matchMedia("(hover: none)").matches) {
      menu = { x: 0, y: 0, items, sheet: true, title };
      return;
    }
    menu = { x: e.clientX, y: e.clientY, items };
  }


  function channelMenu(ch: ChannelState): MenuItem[] {
    return [
      { label: t("sidebar.menu.editChannel"), icon: "edit", action: () => (dialog = { kind: "channel-edit", ch }) },
      {
        label: t("sidebar.menu.markRead"),
        icon: "readAll",
        disabled: ch.last_message_id <= ch.last_read_id && t("sidebar.menu.noUnread"),
        action: () => void app.markRead(ch),
      },
      {
        label: t("sidebar.menu.deleteChannel"),
        icon: "trash",
        danger: true,
        disabled: ch.managed && t("sidebar.menu.channelFromFile"),
        action: () => (dialog = { kind: "channel-delete", ch }),
      },
    ];
  }

  function categoryMenu(cat: Category): MenuItem[] {
    return [
      { label: t("sidebar.menu.editCategory"), icon: "edit", action: () => (dialog = { kind: "category-edit", cat }) },
      { label: t("sidebar.menu.newChannelHere"), icon: "plus", action: () => (dialog = { kind: "channel-new", category: cat.id }) },
      {
        label: t("sidebar.menu.deleteCategory"),
        icon: "trash",
        danger: true,
        disabled: cat.managed && t("sidebar.menu.categoryFromFile"),
        action: () => (dialog = { kind: "category-delete", cat }),
      },
    ];
  }

  const emptyMenu = $derived<MenuItem[]>([
    { label: t("sidebar.menu.newChannel"), icon: "plus", action: () => (dialog = { kind: "channel-new", category: null }) },
    { label: t("sidebar.menu.newCategory"), icon: "folder", action: () => (dialog = { kind: "category-new" }) },
  ]);

  // The "+" of a category: a new channel in it (not after a drag).
  function addTo(e: MouseEvent, id: number): void {
    if (dropped) {
      e.preventDefault();
      dropped = false;
      return;
    }
    dialog = { kind: "channel-new", category: id };
  }

  // A click on a category folds it, unless it ends a drag.
  function toggle(e: MouseEvent, id: number): void {
    if (dropped) {
      e.preventDefault();
      dropped = false;
      return;
    }
    collapsed[id] = !collapsed[id];
  }

  function openSettings(e: MouseEvent) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.goSettings("channels");
  }

  // The home page's summary, at the top of the list on a phone.
  const summary = $derived.by(() => {
    const d = home.data;
    const known = (id: number) => !!channelById(app.state, id);
    const open = d ? d.problems.filter((p) => !p.resolved && known(p.message.channel_id)) : [];
    return {
      // Errors (urgent included) and warnings apart, as on the home page.
      errors: open.filter((p) => severity(p).level === "danger").length,
      warnings: open.filter((p) => severity(p).level === "warn").length,
      quiet: d ? d.quiet.filter((q) => known(q.channel_id)).length : 0,
    };
  });
  // The home page is on screen: "/accueil", or "/" on a computer.
  let wide = $state(!matchMedia(PHONE).matches);
  $effect(() => {
    const mq = matchMedia(PHONE);
    const on = () => (wide = !mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  });
  const homeShown = $derived(app.route.home || (wide && !app.route.channel && !app.route.settings));
  function goHome(e: MouseEvent, path: string) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.navigate(path);
  }

  const linkLabel = $derived({ live: t("sidebar.link.live"), connecting: t("sidebar.link.connecting"), offline: t("sidebar.link.offline") });
</script>

<nav
  class="sidebar"
  aria-label={t("sidebar.channels")}
  use:swipe={{
    dir: -1,
    enabled: () => !app.current && !app.route.settings && !!app.lastPath && !drag,
    onStart: () => (app.peek = true),
    onCommit: () => app.navigate(app.lastPath),
    onEnd: () => (app.peek = false),
    // The last channel comes over the list, as the list does over a channel.
    reveal: () => document.querySelector<HTMLElement>(".layout > main"),
  }}
>
  <header>
    <a class="brand" href="/" onclick={(e) => goHome(e, "/")} title={t("sidebar.home")}
      ><img src="/favicon.svg" alt="" width="22" height="22" />Héraut</a
    >
    <span class="link {app.link}" title={linkLabel[app.link]}><span class="sr-only">{linkLabel[app.link]}</span></span>
    <button class="tool search" onclick={() => (app.searchOpen = true)} title={t("sidebar.search.title")} aria-label={t("sidebar.search")}>
      <Icon name="search" />
    </button>
    <button
      class="tool"
      onclick={() => app.readAll()}
      disabled={unread === 0}
      title={t("sidebar.markAllRead")}
      aria-label={t("sidebar.markAllRead")}
    >
      <Icon name="readAll" />
    </button>
  </header>

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="channels"
    class:dragging={!!drag}
    bind:this={channelsEl}
    oncontextmenu={(e) => openMenu(e, emptyMenu)}
  >
    {#if arrangeError}<p class="arrange-error" role="alert">{arrangeError}</p>{/if}
    <a
      class="summary"
      class:current={homeShown}
      href={HOME_PATH}
      onclick={(e) => goHome(e, HOME_PATH)}
      aria-current={homeShown ? "page" : undefined}
    >
      <span class="summary-body">
        <span class="summary-title">{t("summary.title")}</span>
        <span class="chips">
          {#if summary.errors > 0}
            <span class="chip danger"
              ><span class="chip-dot"></span>{t("summary.errors", { count: summary.errors })}</span
            >
          {/if}
          {#if summary.warnings > 0}
            <span class="chip warn"
              ><span class="chip-dot"></span>{t("summary.warnings", { count: summary.warnings })}</span
            >
          {/if}
          {#if summary.quiet > 0}
            <span class="chip quiet"><span class="chip-dot"></span>{t("summary.quiet", { count: summary.quiet })}</span>
          {/if}
          {#if unread > 0}
            <span class="chip">{t("summary.unread", { count: unread })}</span>
          {/if}
          {#if summary.errors + summary.warnings + summary.quiet === 0 && unread === 0}
            <span class="chip calm">{t("summary.allGood")}</span>
          {/if}
        </span>
      </span>
      <span class="summary-go"><Icon name="forward" size={20} /></span>
    </a>
    {#each list as g, gi (g.category ? `cat-${g.category.id}` : `ch-${g.channels[0].id}`)}
      {#if g.category}
        {@const id = g.category.id}
        {@const cat = g.category}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div
          class="category"
          class:drop-into={drop && !drop.top && drop.row === undefined && drop.category === id}
          class:moving={drag?.cat?.id === id}
          class:held={held?.cat?.id === id}
          class:drop-before={catBefore === `cat-${id}` || (drop?.top && drop.cat === id)}
          data-drop-cat={id}
          data-top
          onpointerdown={(e) => onPointerDown(e, { cat })}
          ontouchstart={(e) => onTouchStart(e, { cat })}
          oncontextmenu={(e) => openMenu(e, categoryMenu(cat), cat.name)}
        >
          <button class="cat-toggle" aria-expanded={!collapsed[id]} onclick={(e) => toggle(e, id)}>
            {#if catIcons}<span class="icon cat-icon" aria-hidden="true"><IconGlyph icon={cat.icon} /></span>{/if}
            <span class="cat-name">{cat.name}</span>
            <span class="chevron" class:folded={collapsed[id]}><Icon name="chevron" size={14} /></span>
          </button>
          <button
            class="cat-add"
            onclick={(e) => addTo(e, id)}
            title={t("sidebar.newChannelIn", { name: cat.name })}
            aria-label={t("sidebar.newChannelIn", { name: cat.name })}
          >
            <Icon name="plus" size={15} />
          </button>
        </div>
      {/if}
      {#each g.channels as ch, index (ch.id)}
        {@const mode = effectiveMode(app.state, ch)}
        {@const active = app.route.channel === ch.slug}
        {#if !(g.category && collapsed[g.category.id]) || active || (ch.unread > 0 && mode !== "mute")}
          <a
            href={channelPath(ch.slug)}
            class="channel"
            class:in-cat={!!g.category}
            class:after-cat={!g.category && index === 0 && gi > 0}
            class:active
            class:muted={mode === "mute"}
            class:unread={ch.unread > 0 && mode !== "mute"}
            class:moving={drag?.ch?.id === ch.id}
            class:held={held?.ch?.id === ch.id}
            class:drop-before={(drop?.row === ch.id && !drop.after) || catBefore === `ch-${ch.id}`}
            class:drop-after={drop?.row === ch.id && drop.after}
            data-drop-ch={ch.id}
            data-cat={g.category?.id ?? ""}
            data-index={index}
            data-top={g.category ? undefined : ""}
            draggable="false"
            aria-current={active ? "page" : undefined}
            onclick={(e) => select(e, ch)}
            onpointerdown={(e) => onPointerDown(e, { ch })}
            ontouchstart={(e) => onTouchStart(e, { ch })}
            oncontextmenu={(e) => openMenu(e, channelMenu(ch), ch.name)}
          >
            <span class="icon" style:color={cssColor(ch.color, "var(--text-faint)")}><IconGlyph icon={ch.icon} fallback="#" /></span>
            <span class="name">{ch.name}</span>
            <!-- The same icons as a thread's modes. -->
            {#if mode === "silent"}<span class="mode" title={t("sidebar.mode.silent")}><Icon name="bellMinus" size={14} /></span>{/if}
            {#if mode === "mute"}<span class="mode" title={t("sidebar.mode.mute")}><Icon name="bellOff" size={14} /></span>{/if}
            {#if ch.unread > 0 && mode !== "mute"}
              <span class="badge {ch.unread_level ?? ''}" aria-label={t("badge.unread", { count: ch.unread }) + levelLabel(ch.unread_level)}
                >{ch.unread > 99 ? "99+" : ch.unread}</span
              >
            {/if}
          </a>
        {/if}
      {/each}
    {/each}
    {#if catDrop !== null && catDrop === top.length}<div class="cat-drop-end" aria-hidden="true"></div>{/if}
    <!-- While a channel moves: after the list, out of any category. -->
    {#if drag?.ch}
      <div class="loose-end" class:drop-into={drop?.top && drop.end} data-drop-end>{t("sidebar.noCategory")}</div>
    {/if}
  </div>

  {#if drag}
    <div class="ghost" class:cat={!!drag.cat} style:left="{drag.x + 12}px" style:top="{drag.y - 16}px" aria-hidden="true">
      {#if drag.ch}
        <span class="icon" style:color={cssColor(drag.ch.color, "var(--text-faint)")}><IconGlyph icon={drag.ch.icon} fallback="#" /></span>
        {drag.ch.name}
      {:else}
        {#if drag.cat.icon}<span class="icon"><IconGlyph icon={drag.cat.icon} /></span>{/if}
        {drag.cat.name}
      {/if}
    </div>
  {/if}

  <footer class:confirming={confirmLogout}>
    <span class="device" title={t("sidebar.thisDevice")}>{app.state.device?.name}</span>
    <a
      class="tool"
      class:active={!!app.route.settings}
      href={settingsPath("channels")}
      onclick={openSettings}
      title={t("sidebar.settings.title")}
      aria-label={t("sidebar.settings")}
    >
      <Icon name="settings" />
    </a>
    <!-- In the Android app, the pairing is the session: unpairing is in the app's own screen. -->
    {#if !inApp}
    <button
      class="tool logout"
      onclick={() => (confirmLogout = !confirmLogout)}
      title={t("sidebar.logout.title")}
      aria-label={t("sidebar.logout")}
      aria-expanded={confirmLogout}
    >
      <Icon name="logout" />
    </button>
    {#if confirmLogout}
      <div class="confirm" role="dialog" aria-label={t("sidebar.logout.confirmLabel")}>
        <p>{t("sidebar.logout.confirm")}</p>
        <div class="confirm-actions">
          <button class="cancel" onclick={() => (confirmLogout = false)}>{t("common.cancel")}</button>
          <!-- svelte-ignore a11y_autofocus -->
          <button class="danger" onclick={() => app.logout()} autofocus>{t("sidebar.logout.do")}</button>
        </div>
      </div>
    {/if}
    {/if}
  </footer>
</nav>

{#if menu}
  <ContextMenu {...menu} close={() => (menu = null)} />
{/if}
{#if dialog}
  <MenuDialog {dialog} close={() => (dialog = null)} />
{/if}

<svelte:window onkeydown={(e) => confirmLogout && e.key === "Escape" && (confirmLogout = false)} />

<style>
  .sidebar {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--bg-side);
    min-width: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 0.75rem 0 1rem;
    height: 48px;
    border-bottom: 1px solid var(--bg-deep);
    flex: none;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-weight: 700;
    color: var(--text-strong);
  }
  .brand:hover {
    text-decoration: none;
  }
  /* The home page's summary, at the top of the list. */
  .summary {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 4px 0 10px;
    padding: 10px 12px 10px 14px;
    min-height: 64px;
    border-radius: 12px;
    background: var(--bg);
    color: var(--text-muted);
  }
  .summary:hover {
    text-decoration: none;
    background: var(--bg-hover);
  }
  .summary.current {
    background: var(--bg-active);
  }
  /* Smaller with a mouse. */
  @media (min-width: 761px) {
    .summary {
      min-height: 0;
      gap: 8px;
      margin: 2px 0 8px;
      padding: 8px 8px 8px 10px;
      border-radius: 8px;
    }
    .summary-body {
      gap: 5px;
    }
    .chip {
      padding: 1px 8px;
      font-size: 0.78rem;
    }
    .summary-go :global(svg) {
      width: 16px;
      height: 16px;
    }
  }
  .summary-go {
    display: flex;
    flex: none;
  }
  .summary-body {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .summary-title {
    font-size: 0.75rem;
    font-weight: 700;
    letter-spacing: 0.07em;
    text-transform: uppercase;
    color: var(--text-faint);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--text-strong) 12%, transparent);
    color: var(--text-strong);
    font-size: 0.875rem;
    font-weight: 600;
  }
  .chip.danger {
    background: color-mix(in srgb, var(--tone-error) 18%, transparent);
    color: color-mix(in srgb, var(--tone-error) 45%, var(--text-strong));
  }
  .chip.warn {
    background: color-mix(in srgb, var(--tone-warning) 16%, transparent);
    color: color-mix(in srgb, var(--tone-warning) 55%, var(--text-strong));
  }
  /* A channel gone quiet is news, not an alert: a neutral blue. */
  .chip.quiet {
    background: color-mix(in srgb, var(--info) 16%, transparent);
    color: color-mix(in srgb, var(--info) 50%, var(--text-strong));
  }
  .chip.quiet .chip-dot {
    background: var(--info);
  }
  .chip.calm {
    background: none;
    padding-left: 0;
    color: var(--text-muted);
    font-weight: 400;
  }
  .chip-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
  }
  .chip.danger .chip-dot {
    background: var(--tone-error);
  }
  .chip.warn .chip-dot {
    background: var(--tone-warning);
  }
  .brand img {
    border-radius: 5px;
  }
  .link {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
  }
  .link.live {
    background: var(--ok);
  }
  .link.offline {
    background: var(--danger);
  }
  /* Icon buttons of the header and footer. */
  .tool {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .tool:hover:not(:disabled),
  .tool.active {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .tool:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .search {
    margin-left: auto;
  }
  .tool.logout {
    color: var(--danger);
  }
  .tool.logout:hover,
  .confirming .tool.logout {
    background: color-mix(in srgb, var(--danger) 15%, transparent);
    color: var(--danger);
  }
  .confirm {
    position: absolute;
    right: 0.5rem;
    bottom: calc(100% + 0.4rem);
    z-index: 5;
    width: max-content;
    max-width: calc(var(--side-width) - 1rem);
    padding: 0.75rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-side);
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.3);
    color: var(--text);
  }
  .confirm p {
    margin: 0 0 0.6rem;
  }
  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.4rem;
  }
  .confirm-actions button {
    padding: 0.35rem 0.7rem;
    border-radius: 5px;
    font-weight: 500;
  }
  .confirm-actions .cancel {
    color: var(--text-muted);
  }
  .confirm-actions .cancel:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .confirm-actions .danger {
    background: var(--danger);
    color: var(--on-danger);
  }
  .channels {
    flex: 1;
    overflow-y: auto;
    padding: 0.5rem;
  }
  /* A category, a section title: a thin line above it, small spaced
     capitals, a dimmed icon, the chevron (turned when folded) right after
     its name, and on the right a "+" for a new channel in it. Its channels
     are indented under it. */
  .category {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    width: 100%;
    margin-top: 0.9rem;
    padding: 0.55rem 0.25rem 0.15rem 0.5rem;
    border-top: 1px solid var(--separator);
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.07em;
    color: var(--text-faint);
  }
  .channels > .category:first-child,
  .channels > .summary + .category {
    margin-top: 0.25rem;
    border-top-color: transparent;
  }
  .cat-toggle {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.2rem 0;
    font: inherit;
    letter-spacing: inherit;
    text-transform: inherit;
    color: inherit;
    text-align: left;
  }
  .cat-toggle:hover {
    color: var(--text);
  }
  .cat-icon {
    font-size: 0.8rem;
    letter-spacing: 0;
    opacity: 0.75;
  }
  .cat-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .chevron {
    display: inline-flex;
    flex: none;
    opacity: 0.8;
    transition: transform 150ms ease-out;
  }
  .cat-add {
    flex: none;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 4px;
    color: var(--text-muted);
    opacity: 0;
  }
  .category:hover .cat-add,
  .cat-add:focus-visible {
    opacity: 1;
  }
  .cat-add:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  @media (hover: none) {
    .cat-add {
      opacity: 1;
    }
  }
  .channel.in-cat {
    margin-left: 0.5rem;
  }
  /* Channels without a category after a category: set apart from its
     channels by the same line as a category's title. */
  .channel.after-cat {
    position: relative;
    margin-top: calc(0.9rem + 1px);
  }
  .channel.after-cat::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: calc(-0.45rem - 1px);
    border-top: 1px solid var(--separator);
  }
  .chevron.folded {
    transform: rotate(-90deg);
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
  .channel {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.4rem 0.5rem;
    margin: 1px 0;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .channel:hover {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .channel.active {
    background: var(--bg-active);
    color: var(--text-strong);
  }
  .channel.unread {
    color: var(--text-strong);
    font-weight: 600;
  }
  .channel.muted {
    opacity: 0.5;
  }
  /* Moving a channel or a category: no text selection nor link preview on
     a long press. */
  .channel,
  .category {
    -webkit-touch-callout: none;
    user-select: none;
  }
  .dragging {
    cursor: grabbing;
  }
  .dragging .channel:hover {
    background: none;
  }
  .channel.moving,
  .category.moving {
    opacity: 0.35;
  }
  .channel.held,
  .category.held {
    background: var(--bg-active);
    border-radius: 4px;
  }
  .category.drop-before {
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .cat-drop-end {
    height: 2px;
    margin-top: 0.5rem;
    background: var(--accent);
  }
  .ghost.cat {
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.02em;
  }
  .channel.drop-before {
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .channel.drop-after {
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .loose-end {
    margin: 0.5rem 0.5rem 0;
    padding: 0.5rem;
    border: 1px dashed var(--border);
    border-radius: 4px;
    color: var(--text-faint);
    font-size: 0.75rem;
    text-align: center;
  }
  .loose-end.drop-into,
  .category.drop-into {
    color: var(--text-strong);
    background: var(--bg-active);
    border-radius: 4px;
  }
  .ghost {
    position: fixed;
    z-index: 50;
    pointer-events: none;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.4rem 0.75rem;
    border-radius: 6px;
    background: var(--bg-active);
    color: var(--text-strong);
    font-weight: 600;
    box-shadow: 0 4px 14px rgb(0 0 0 / 0.4);
    white-space: nowrap;
  }
  .arrange-error {
    margin: 0 0 0.5rem;
    padding: 0.4rem 0.5rem;
    border-radius: 4px;
    background: var(--danger);
    color: var(--on-danger);
    font-size: 0.8rem;
  }
  .icon {
    flex: none;
    width: 1.25rem;
    text-align: center;
    font-weight: 700;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mode {
    flex: none;
    color: var(--text-faint);
  }
  .badge {
    /* Odd: the 9 px digits get as much room above as below. */
    --badge-h: 21px;
    min-width: var(--badge-h);
    padding: 0 0.35rem;
    border-radius: 999px;
    background: color-mix(in srgb, var(--text-strong) 12%, transparent);
    color: var(--text-strong);
    font-size: 0.75rem;
    font-weight: 700;
    line-height: var(--badge-h);
    text-align: center;
  }
  /* An open problem among the unread messages: its tone, tinted as the
     overview's chips. */
  .badge.danger {
    background: color-mix(in srgb, var(--tone-error) 18%, transparent);
    color: color-mix(in srgb, var(--tone-error) 45%, var(--text-strong));
  }
  .badge.warn {
    background: color-mix(in srgb, var(--tone-warning) 16%, transparent);
    color: color-mix(in srgb, var(--tone-warning) 55%, var(--text-strong));
  }
  /* Centre the digits, not the line: it leaves more room under them than
     above, so they sat a bit low. */
  @supports (text-box: trim-both cap alphabetic) {
    .badge {
      /* Drawn as one piece: the digits keep their place in the disc
         wherever the badge falls between two pixels. */
      will-change: transform;
      line-height: 1;
      text-box: trim-both cap alphabetic;
      padding-block: calc((var(--badge-h) - 1cap) / 2);
    }
  }
  footer {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.4rem 0.5rem 0.4rem 1rem;
    background: var(--bg-deep);
    font-size: 0.85rem;
    flex: none;
  }
  .device {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-muted);
  }
  /* On a phone: bigger text and rows of a finger's size (44 px), like a
     list of settings. */
  @media (max-width: 760px) {
    .channels {
      padding: 0.5rem 0.75rem;
    }
    .channel {
      min-height: 44px;
      padding: 0.5rem 0.6rem;
      gap: 0.75rem;
      font-size: 17px;
    }
    .channel .icon {
      width: 24px;
      font-size: 19px;
    }
    .category {
      margin-top: 1.1rem;
      padding: 0.7rem 0.25rem 0.2rem 0.6rem;
      font-size: 12px;
    }
    .cat-toggle {
      gap: 0.6rem;
    }
    .cat-icon {
      width: 24px;
      font-size: 15px;
    }
    .cat-add {
      width: 36px;
      height: 36px;
    }
    .channel.in-cat {
      margin-left: 0.6rem;
    }
    .badge {
      --badge-h: 23px;
      font-size: 12px;
    }
    header .brand {
      font-size: 17px;
    }
  }
</style>
