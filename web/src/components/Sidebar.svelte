<script lang="ts">
  import IconGlyph from "./IconGlyph.svelte";
  import { app } from "../lib/app.svelte";
  import { effectiveMode, groups, levelLabel, totalUnread } from "../lib/model";
  import { i18n, t } from "../lib/i18n.svelte";
  import { REPO_URL, docsUrl, markReleaseSeen, notesUrl, openExternal, seenRelease } from "../lib/about";
  import { channelColor } from "../lib/format";
  import { channelPath, HOME_PATH, itemPath, NEW_ITEM, SETTINGS_PATH } from "../lib/router";
  import EmptyState from "./EmptyState.svelte";
  import { MODES, modeLabel, newChannelIn } from "../lib/settings";
  import type { Mode } from "../lib/types";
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


  // The version: a menu of Héraut's pages, and a newer release if the
  // server saw one, marked by a dot until the menu is opened once.
  let seen = $state(seenRelease());
  const newerUnseen = $derived(!!app.latestVersion && seen !== app.latestVersion);
  function openAbout(e: MouseEvent): void {
    const items: MenuItem[] = [];
    if (app.latestVersion) {
      const v = app.latestVersion;
      items.push({ label: t("sidebar.about.newer", { version: v }), icon: "upgrade", action: () => openExternal(notesUrl(v)) });
      markReleaseSeen(v);
      seen = v;
    }
    items.push(
      { label: t("sidebar.about.docs"), icon: "book", separator: items.length > 0, action: () => openExternal(docsUrl(i18n.lang)) },
      { label: t("sidebar.about.notes"), icon: "notes", action: () => openExternal(notesUrl(app.serverVersion)) },
      { label: t("sidebar.about.code"), icon: "code", action: () => openExternal(REPO_URL) },
    );
    const title = t("sidebar.about", { version: app.serverVersion });
    if (matchMedia("(hover: none)").matches) {
      menu = { x: 0, y: 0, items, sheet: true, title };
      return;
    }
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    menu = { x: r.left, y: r.bottom + 4, items };
  }

  // Whether a category shows any channel: folded, only the one open and
  // those with unread messages (not muted) stay.
  function shownChannels(chs: ChannelState[], folded: boolean | undefined): boolean {
    return chs.some((ch) => !folded || app.route.channel === ch.slug || (ch.unread > 0 && effectiveMode(app.state, ch) !== "mute"));
  }

  // A channel's form, a new one (in a category or not): their screen in
  // the settings.
  function editChannel(ch: ChannelState): void {
    app.navigate(itemPath("channels", ch.slug));
  }
  function newChannel(category: number | null): void {
    newChannelIn(category);
    app.navigate(itemPath("channels", NEW_ITEM));
  }
  // This device's notifications for a channel: null follows the channel.
  async function setMode(ch: ChannelState, m: Mode | null): Promise<void> {
    const id = app.state.device?.id;
    if (!id) return;
    try {
      await api.setChannelSettings(id, { [ch.id]: m });
    } catch (e) {
      app.failed(e);
    }
  }

  function channelMenu(ch: ChannelState): MenuItem[] {
    const own = app.state.settings[String(ch.id)];
    return [
      {
        label: t("sidebar.menu.markRead"),
        icon: "readAll",
        disabled: ch.last_message_id <= ch.last_read_id && t("sidebar.menu.noUnread"),
        action: () => void app.markRead(ch),
      },
      {
        label: t("notifications.default", { mode: modeLabel(ch.default_mode) }),
        section: t("sidebar.menu.notifications"),
        checked: own === undefined,
        action: () => void setMode(ch, null),
      },
      ...MODES.map((m) => ({ label: modeLabel(m), checked: own === m, action: () => void setMode(ch, m) })),
      { label: t("sidebar.menu.editChannel"), icon: "edit", separator: true, action: () => editChannel(ch) },
      {
        label: t("sidebar.menu.deleteChannel"),
        icon: "trash",
        danger: true,
        separator: true,
        disabled: ch.managed && t("sidebar.menu.channelFromFile"),
        action: () => (dialog = { kind: "channel-delete", ch }),
      },
    ];
  }

  function categoryMenu(cat: Category): MenuItem[] {
    return [
      { label: t("sidebar.menu.editCategory"), icon: "edit", action: () => (dialog = { kind: "category-edit", cat }) },
      { label: t("sidebar.menu.newChannelHere"), icon: "plus", action: () => newChannel(cat.id) },
      {
        label: t("sidebar.menu.deleteCategory"),
        icon: "trash",
        danger: true,
        separator: true,
        disabled: cat.managed && t("sidebar.menu.categoryFromFile"),
        action: () => (dialog = { kind: "category-delete", cat }),
      },
    ];
  }

  const emptyMenu = $derived<MenuItem[]>([
    { label: t("sidebar.menu.newChannel"), icon: "plus", action: () => newChannel(null) },
    { label: t("sidebar.menu.newCategory"), icon: "folder", action: () => (dialog = { kind: "category-new" }) },
  ]);

  // The "+" of a category: a new channel in it (not after a drag).
  function addTo(e: MouseEvent, id: number): void {
    if (dropped) {
      e.preventDefault();
      dropped = false;
      return;
    }
    newChannel(id);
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
    app.navigate(SETTINGS_PATH);
  }

  // The home page's summary, on the home row.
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

  // The home row's badges: open errors and warnings, quiet channels.
  const homeBadges = $derived(
    [
      { level: "danger", count: summary.errors, label: t("summary.errors", { count: summary.errors }) },
      { level: "warn", count: summary.warnings, label: t("summary.warnings", { count: summary.warnings }) },
      { level: "quiet", count: summary.quiet, label: t("summary.quiet", { count: summary.quiet }) },
    ].filter((b) => b.count > 0),
  );
  const homeMenu = $derived<MenuItem[]>([
    {
      label: t("sidebar.markAllRead"),
      icon: "readAll",
      disabled: unread === 0 && t("sidebar.menu.noUnread"),
      action: () => void app.readAll(),
    },
  ]);
  const modKey = /Mac|iPhone|iPad/.test(navigator.userAgent) ? "⌘" : "Ctrl";

  const linkLabel = $derived({ live: t("sidebar.link.live"), connecting: t("sidebar.link.connecting"), offline: t("sidebar.link.offline") });
</script>

<nav
  class="sidebar"
  aria-label={t("sidebar.channels")}
  use:swipe={{
    dir: -1,
    enabled: () => !app.current && !app.route.settings && !drag,
    onStart: () => (app.peek = true),
    onCommit: () => app.navigate(app.lastPath || HOME_PATH),
    onEnd: () => (app.peek = false),
    // The last channel (or the home page) comes over the list, as the list
    // does over a channel.
    reveal: () => document.querySelector<HTMLElement>(".layout > main"),
  }}
>
  <header>
    <a class="brand" href="/" onclick={(e) => goHome(e, "/")} title={t("sidebar.home")}>
      <!-- The pennant of web/icons, its H cut out. -->
      <svg width="28" height="28" viewBox="0 0 64 64" aria-hidden="true"
        ><path
          fill="var(--logo)"
          fill-rule="evenodd"
          d="M16 12H48V52L40 45 32 52 24 45 16 52ZM23.75 20.75H28.25V29.75H35.75V20.75H40.25V43.25H35.75V34.25H28.25V43.25H23.75Z"
        /></svg
      >Héraut</a
    >
    {#if app.serverVersion}
      <button
        class="version"
        class:newer={newerUnseen}
        onclick={openAbout}
        title={app.latestVersion ? t("sidebar.about.newerHint", { version: app.latestVersion }) : t("sidebar.serverVersion")}
        aria-haspopup="menu"
        ><span class="version-text">{app.serverVersion}</span>{#if newerUnseen}<span class="dot" aria-hidden="true"></span>{/if}</button
      >
    {/if}
  </header>

  <div class="top-links">
    <a
      class="row"
      class:current={homeShown}
      href={HOME_PATH}
      onclick={(e) => goHome(e, HOME_PATH)}
      oncontextmenu={(e) => openMenu(e, homeMenu, t("sidebar.home"))}
      aria-current={homeShown ? "page" : undefined}
    >
      <span class="icon"><Icon name="home" size={17} /></span>
      <span class="name">{t("sidebar.home")}</span>
      {#each homeBadges as b (b.level)}
        <span class="badge {b.level}" title={b.label}><span aria-hidden="true">{b.count}</span><span class="sr-only">{b.label}</span></span>
      {/each}
    </a>
    <button class="row" onclick={() => app.openSearch()} title={t("sidebar.search.title")}>
      <span class="icon"><Icon name="search" size={17} /></span>
      <span class="name">{t("sidebar.search")}</span>
      <kbd class="keys">{modKey} K</kbd>
    </button>
  </div>

  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="channels"
    class:dragging={!!drag}
    bind:this={channelsEl}
    oncontextmenu={(e) => openMenu(e, emptyMenu)}
  >
    {#if arrangeError}<p class="arrange-error" role="alert">{arrangeError}</p>{/if}
    {#each list as g, gi (g.category ? `cat-${g.category.id}` : `ch-${g.channels[0].id}`)}
      {#if g.category}
        {@const id = g.category.id}
        {@const cat = g.category}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div
          class="category"
          class:bare={!shownChannels(g.channels, collapsed[id])}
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
            <span class="icon" style:color={channelColor(ch.color)}><IconGlyph icon={ch.icon} fallback="#" /></span>
            <span class="name">{ch.name}</span>
            <!-- The same icons as a thread's modes. -->
            {#if mode === "silent"}<span class="mode" title={t("sidebar.mode.silent")}><Icon name="bellMinus" size={14} /></span>{/if}
            {#if mode === "mute"}<span class="mode" title={t("sidebar.mode.mute")}><Icon name="bellOff" size={14} /></span>{/if}
            {#if ch.unread > 0 && mode !== "mute"}
              <span class="badge {ch.unread_level ?? ''}"
                ><span aria-hidden="true">{ch.unread > 99 ? "99+" : ch.unread}</span><span class="sr-only"
                  >{t("badge.unread", { count: ch.unread }) + levelLabel(ch.unread_level)}</span
                ></span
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
    <!-- No channel yet: on a phone, the list is the screen. -->
    {#if app.state.channels.length === 0}
      <div class="no-channel">
        <EmptyState title={t("app.noChannel")} compact>
          {#snippet icon()}<Icon name="hash" size={20} />{/snippet}
          {#snippet hint()}{t("app.noChannel.hint")}{/snippet}
          {#snippet action()}
            <a class="btn primary" href={itemPath("channels", NEW_ITEM)} onclick={(e) => goHome(e, itemPath("channels", NEW_ITEM))}
              ><Icon name="plus" size={16} />{t("sidebar.menu.newChannel")}</a
            >
          {/snippet}
        </EmptyState>
      </div>
    {/if}
  </div>

  {#if drag}
    <div class="ghost" class:cat={!!drag.cat} style:left="{drag.x + 12}px" style:top="{drag.y - 16}px" aria-hidden="true">
      {#if drag.ch}
        <span class="icon" style:color={channelColor(drag.ch.color)}><IconGlyph icon={drag.ch.icon} fallback="#" /></span>
        {drag.ch.name}
      {:else}
        {#if drag.cat.icon}<span class="icon"><IconGlyph icon={drag.cat.icon} /></span>{/if}
        {drag.cat.name}
      {/if}
    </div>
  {/if}

  <footer class:confirming={confirmLogout}>
    <span class="link {app.link}" role="img" aria-label={linkLabel[app.link]} title={linkLabel[app.link]}></span>
    <!-- The server; its state instead while not connected. -->
    {#if app.link === "live"}
      <span class="host" title={t("sidebar.server")}>{location.host}</span>
    {:else}
      <span class="host {app.link}">{linkLabel[app.link]}</span>
    {/if}
    <a
      class="tool"
      class:active={!!app.route.settings}
      href={SETTINGS_PATH}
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
  /* Sizes of the redesign: rows of 36 px (44 px on a phone), 13/20 text,
     22 px between the blocks. */
  .sidebar {
    display: flex;
    flex-direction: column;
    gap: 22px;
    height: 100%;
    padding: 20px 12px;
    background: var(--bg-side);
    min-width: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 36px;
    padding: 0 8px;
    flex: none;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 700;
    color: var(--text-strong);
  }
  .brand:hover {
    text-decoration: none;
  }
  /* The version opens a menu; a dot marks a newer release not seen yet. */
  .version {
    margin-left: auto;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 5px;
    padding: 4px 6px;
    margin-right: -6px;
    border-radius: 6px;
    font-size: 0.6875rem;
    line-height: 0.875rem;
    color: var(--text-muted);
  }
  .version:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .version-text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .dot {
    flex: none;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--info);
  }

  /* Home and search, set apart from the channels by a hairline across the
     sidebar, halfway through the gap between the blocks. */
  .top-links {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: none;
    margin: 0 -12px -11px;
    padding: 0 12px 11px;
    border-bottom: 1px solid var(--border);
  }
  .row,
  .channel {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    height: 36px;
    font-size: 0.875rem;
    line-height: 1.25rem;
    padding: 0 10px;
    border-radius: 8px;
    color: var(--text-muted);
    text-align: left;
    transition:
      background-color var(--dur-fast) ease-out,
      color var(--dur-fast) ease-out;
  }
  .row {
    color: var(--text);
  }
  .row:hover,
  .channel:hover {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .row.current,
  .channel.active {
    background: var(--bg-active);
    color: var(--text-strong);
    font-weight: 550;
  }
  .channel.unread {
    color: var(--text-strong);
    font-weight: 550;
  }
  .channel.muted {
    opacity: 0.5;
  }
  .icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 17px;
    height: 17px;
    font-weight: 700;
  }
  /* An icon glyph is 1.1em: 16-17 px. */
  .channel .icon,
  .ghost .icon {
    font-size: 15px;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .keys {
    flex: none;
    padding: 0 6px;
    border-radius: 5px;
    background: var(--bg-hover);
    color: var(--text-muted);
    font: inherit;
    font-size: 0.6875rem;
    line-height: 0.875rem;
  }
  @media (hover: none) {
    .keys {
      display: none;
    }
  }
  .mode {
    flex: none;
    color: var(--text-muted);
  }

  .badge + .badge {
    margin-left: -6px;
  }

  .channels {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    /* Room for the focus ring, which overflow would cut. */
    margin: -2px;
    padding: 2px;
  }
  .channel {
    margin-top: 2px;
  }
  /* On a computer, a category's channels hang from a line that starts under
     its icon, as a thread's messages hang from their rail. On a phone, a
     hairline under the category's heading sets it apart instead. */
  @media (min-width: 761px) {
    .channel.in-cat {
      position: relative;
      width: calc(100% - 20px);
      margin-left: 20px;
    }
    .channel.in-cat::before {
      content: "";
      position: absolute;
      top: -2px;
      bottom: 0;
      left: -3.5px; /* centre under the category's icon (10 + 17 / 2 px) */
      width: 2px;
      background: var(--border);
    }
  }
  @media (max-width: 760px) {
    .category {
      position: relative;
      margin-bottom: 4px;
    }
    .category::after {
      content: "";
      position: absolute;
      left: 12px; /* from the category's icon to the edge */
      right: 0;
      bottom: 0;
      height: 1px;
      background: var(--border);
    }
    /* Folded with nothing left under it, or empty: no line. */
    .category.bare {
      margin-bottom: 0;
    }
    .category.bare::after {
      display: none;
    }
  }
  /* A category: a section heading (small capitals, muted), folded by a
     click (chevron), with a "+" for a new channel in it on hover. */
  .category {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 22px;
    padding: 0 4px 0 10px;
    height: 28px;
    color: var(--text-muted);
  }
  .channels > .category:first-child {
    margin-top: 0;
  }
  .channel.after-cat {
    margin-top: 22px;
  }
  .cat-toggle {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 100%;
    font-size: 0.71875rem;
    font-weight: 650;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: inherit;
    text-align: left;
  }
  .cat-toggle:hover {
    color: var(--text);
  }
  /* In the channels' icon box (same centre), at its size from before the
     small capitals. */
  .cat-icon {
    font-size: 0.8125rem;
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
    transition: transform var(--dur-mid) ease-out;
  }
  .chevron.folded {
    transform: rotate(-90deg);
  }
  .cat-add {
    flex: none;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 6px;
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
  @media (prefers-reduced-motion: reduce) {
    .chevron,
    .row,
    .channel {
      transition: none;
    }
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
    border-radius: 8px;
  }
  .category.drop-before,
  .channel.drop-before {
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .channel.drop-after {
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .cat-drop-end {
    height: 2px;
    margin-top: 8px;
    background: var(--accent);
  }
  .loose-end {
    margin-top: 8px;
    padding: 8px;
    border: 1px dashed var(--border);
    border-radius: 8px;
    color: var(--text-muted);
    font-size: 0.75rem;
    text-align: center;
  }
  .loose-end.drop-into,
  .category.drop-into {
    color: var(--text-strong);
    background: var(--bg-active);
    border-radius: 8px;
  }
  .ghost {
    position: fixed;
    z-index: 50;
    pointer-events: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 12px;
    border-radius: 8px;
    background: var(--bg-over);
    color: var(--text-strong);
    font-weight: 550;
    box-shadow: var(--shadow-over);
    white-space: nowrap;
  }
  .arrange-error {
    margin: 0 0 8px;
    padding: 6px 10px;
    border-radius: 8px;
    background: var(--danger);
    color: var(--on-danger);
    font-size: 0.75rem;
    line-height: 1rem;
  }

  /* Footer: connection dot, server, settings and logout on one line. */
  footer {
    position: relative;
    display: flex;
    align-items: center;
    gap: 2px;
    margin: auto -12px -20px;
    padding: 12px 12px 20px 22px;
    border-top: 1px solid var(--border);
    flex: none;
  }
  .link {
    flex: none;
    width: 8px;
    height: 8px;
    margin-right: 6px;
    border-radius: 50%;
    background: var(--warn);
  }
  .link.live {
    background: var(--ok);
  }
  .link.offline {
    background: var(--danger);
  }
  .host {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .host.offline {
    color: var(--danger);
  }
  .tool {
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
  .tool:hover,
  .tool.active {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .tool.logout:hover,
  .confirming .tool.logout {
    background: color-mix(in srgb, var(--danger) 15%, transparent);
    color: var(--danger);
  }
  .confirm {
    position: absolute;
    right: 8px;
    bottom: calc(100% + 6px);
    z-index: 5;
    width: max-content;
    max-width: calc(var(--side-width) - 16px);
    padding: 12px;
    border: 1px solid var(--border-over);
    border-radius: 10px;
    background: var(--bg-over);
    box-shadow: var(--shadow-over);
    color: var(--text);
  }
  .confirm p {
    margin: 0 0 10px;
  }
  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 6px;
  }
  .confirm-actions button {
    height: 28px;
    padding: 0 10px;
    border-radius: 6px;
    font-weight: 550;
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

  /* On a phone: rows of a finger's size (44 px). */
  @media (max-width: 760px) {
    .sidebar {
      gap: 20px;
      padding: 16px 12px 20px;
    }
    .top-links {
      margin-bottom: -10px;
      padding-bottom: 10px;
    }
    header {
      height: 44px;
      padding: 0 12px 0 10px;
    }
    /* The menu of a phone app: 16 px text in 48 px rows, larger icons,
       labels and badges. */
    .row,
    .channel {
      height: 48px;
      gap: 14px;
      padding: 0 12px;
      font-size: 1rem;
      line-height: 1.375rem;
    }
    .icon {
      width: 22px;
      height: 22px;
    }
    .row .icon :global(svg) {
      width: 21px;
      height: 21px;
    }
    .channel .icon {
      font-size: 19px;
    }
    .badge {
      min-width: 26px;
      font-size: 0.8125rem;
      line-height: 1.5rem;
    }
    .mode :global(svg) {
      width: 17px;
      height: 17px;
    }
    .category {
      height: 40px;
      padding-left: 12px;
    }
    .cat-toggle {
      font-size: 0.75rem;
    }
    .cat-icon {
      font-size: 0.9375rem;
    }
    .host {
      font-size: 0.875rem;
      line-height: 1.25rem;
    }
    .cat-add {
      width: 36px;
      height: 36px;
    }
    .tool {
      width: 44px;
      height: 44px;
    }
    footer {
      padding-left: 24px;
    }
  }
  .no-channel {
    display: none;
  }
  @media (max-width: 760px) {
    .no-channel {
      display: block;
    }
  }
</style>
