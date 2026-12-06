<script lang="ts">
  import IconGlyph from "./IconGlyph.svelte";
  import { isMono, parseIcon } from "../lib/icons";
  import { app } from "../lib/app.svelte";
  import { localImage, safeUrl } from "../lib/embed";
  import { dateParts, fullDate, shortDate } from "../lib/format";
  import type { Message } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import Content from "./Content.svelte";
  import Embed from "./Embed.svelte";
  import MessageActions from "./MessageActions.svelte";
  import Icon from "./Icon.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import { channelById, threadMode } from "../lib/model";
  import { messageSource } from "../lib/source";
  import { threadModeInfo, threadModeItems } from "../lib/threadmode";
  import type { Snippet } from "svelte";

  // readonly hides the actions (demo page). footer goes under the
  // message, inside its block (the button of its thread). alone: a
  // message on its own, outside a timeline (the preview of the
  // settings): its time on the title's line, no rail nor tone icon.
  let {
    message: m,
    readonly = false,
    alone = false,
    footer,
  }: { message: Message; readonly?: boolean; alone?: boolean; footer?: Snippet } = $props();
  let confirming = $state(false);
  const clickUrl = $derived(safeUrl(m.click_url));
  // A problem (urgent, error, warning) can be marked as resolved by hand.
  const problem = $derived(m.priority === "urgent" || m.tone === "error" || m.tone === "warning");
  const resolvedAt = $derived(m.id in app.resolutions ? app.resolutions[m.id] : (m.resolved_at ?? null));
  // Put aside to deal with later ("À traiter"), listed on the home page.
  const todoAt = $derived(m.id in app.todos ? app.todos[m.id] : (m.todo_at ?? null));
  const toggleTodo = () => void app.setTodo(m.id, !todoAt);

  // Avatar: the sender's image, else its emoji, else its initial on a
  // colour derived from its name. None without a sender nor avatar.
  const avatarImage = $derived(localImage(m.author_icon));
  let imageFailed = $state(false);
  const hasAvatar = $derived(!!(avatarImage || m.author_emoji || m.author_name));
  // An icon name (mdi-server, sh-gatus): a monochrome icon is drawn in
  // white on the colour, a logo on its own.
  const avatarIcon = $derived(parseIcon(m.author_emoji));
  // 1-2 letters given as avatar: drawn like the initial.
  const letters = $derived(/^[\p{L}\p{N}]{1,2}$/u.test(m.author_emoji ?? "") ? m.author_emoji!.toUpperCase() : "");
  const initial = $derived(Array.from(m.author_name?.trim() ?? "")[0]?.toUpperCase() ?? "");
  const hue = $derived(hash(m.author_name ?? "") % 360);
  function hash(s: string): number {
    let h = 0;
    for (const c of s) h = (h * 31 + c.codePointAt(0)!) >>> 0;
    return h;
  }

  // The tone, on the rail (urgent without one: an error). Errors,
  // warnings and urgent messages are cards, named by their tone.
  const tone = $derived(m.tone ?? (m.priority === "urgent" ? "error" : null));
  const card = $derived(problem);
  const TONE_ICON = { error: "toneError", warning: "toneWarning", success: "toneSuccess", info: "toneInfo" } as const;
  const toneText = $derived.by(() => {
    if (m.priority !== "urgent") return tone ? t(`tone.${tone}`) : "";
    if (!m.tone || m.tone === "error") return t("message.errorUrgent");
    if (m.tone === "warning") return t("message.warningUrgent");
    return `${t(`tone.${m.tone}`)} · ${t("common.urgent")}`;
  });
  const clock = $derived(dateParts(m.created_at).time);

  // The thread's notifications (for every device): set from the actions,
  // shown on its latest message when quieted.
  const tmode = $derived(threadMode(app.state, m.channel_id, m.thread_key));
  const tinfo = $derived(threadModeInfo(tmode));
  let modeMenu = $state<{ x: number; y: number; sheet: boolean } | null>(null);
  function openModeMenu(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    modeMenu = { x: r.left, y: r.bottom + 4, sheet: false };
  }
  const setMode = (mode: "" | "silent" | "mute") => void app.setThreadMode(m.channel_id, m.thread_key!, mode);

  // --- long press (touch) ---
  const LONG_PRESS = 500; // ms
  const sheetChannel = $derived(channelById(app.state, m.channel_id));
  let sheet = $state(false);
  let copied = $state<"text" | "json" | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let origin = { x: 0, y: 0 };
  // The click that ends a long press must not follow a link.
  let swallow = false;

  function openSheet() {
    cancel();
    confirming = false;
    copied = null;
    sheet = true;
    swallow = true;
  }
  function closeSheet() {
    sheet = false;
    confirming = false;
  }
  function down(e: PointerEvent) {
    if (e.pointerType !== "touch") return;
    swallow = false;
    origin = { x: e.clientX, y: e.clientY };
    timer = setTimeout(openSheet, LONG_PRESS);
  }
  function move(e: PointerEvent) {
    // A scroll is not a long press.
    if (timer && Math.hypot(e.clientX - origin.x, e.clientY - origin.y) > 10) cancel();
  }
  function cancel() {
    clearTimeout(timer);
    timer = undefined;
  }
  // Android also fires contextmenu on a long press: the sheet replaces the
  // browser's menu.
  function contextMenu(e: MouseEvent) {
    if (!matchMedia("(hover: none)").matches) return;
    e.preventDefault();
    if (!sheet) openSheet();
  }
  function swallowClick(e: MouseEvent) {
    if (!swallow) return;
    swallow = false;
    e.preventDefault();
    e.stopPropagation();
  }
  const plainText = () =>
    [m.title, m.content, ...(m.embeds ?? []).flatMap((e) => [e.title, e.description])].filter(Boolean).join("\n");
  const jsonText = () => messageSource(m, channelById(app.state, m.channel_id)?.slug);
  // From the sheet: says so on its button, then closes it.
  async function copy(what: "text" | "json") {
    try {
      await navigator.clipboard.writeText(what === "text" ? plainText() : jsonText());
      copied = what;
      setTimeout(closeSheet, 600);
    } catch {
      copied = null;
    }
  }

  // More actions (computer): a menu under "⋯", whose icon turns to a check
  // for a moment once something is copied.
  let moreMenu = $state<{ x: number; y: number } | null>(null);
  let moreCopied = $state(false);
  function openMoreMenu(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    moreMenu = { x: r.left, y: r.bottom + 4 };
  }
  async function copyFromMenu(text: string) {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      return;
    }
    moreCopied = true;
    setTimeout(() => (moreCopied = false), 1500);
  }
  const moreItems = $derived<MenuItem[]>([
    { label: t("message.copyText"), icon: "copy", action: (): void => void copyFromMenu(plainText()) },
    { label: t("message.copyJson"), icon: "braces", action: (): void => void copyFromMenu(jsonText()) },
  ]);
</script>

<!-- The sender: its avatar (image, icon, emoji or initial on a colour
     from its name), then its name. -->
{#snippet sender()}
  {#if hasAvatar}
    <span class="avatar" style:--hue={hue}>
      {#if avatarImage && !imageFailed}
        <img src={avatarImage} alt="" referrerpolicy="no-referrer" loading="lazy" onerror={() => (imageFailed = true)} />
      {:else if avatarIcon}
        <span class={isMono(avatarIcon) ? "initial glyph" : "logo"}><IconGlyph icon={m.author_emoji} fallback={initial || "?"} /></span>
      {:else if m.author_emoji && !letters}
        <span class="emoji">{m.author_emoji}</span>
      {:else}
        <span class="initial">{letters || initial || "?"}</span>
      {/if}
    </span>
  {/if}
  {#if m.author_name}<span class="author">{m.author_name}</span>{/if}
{/snippet}

<!-- Actions: a floating bar on hover (mouse), a sheet after a long
     press (touch). -->
<article
  class="message {m.priority}"
  class:card
  class:threaded={!!footer}
  class:alone
  data-tone={tone}
  id="m{m.id}"
  onpointerdown={down}
  onpointermove={move}
  onpointerup={cancel}
  onpointercancel={cancel}
  oncontextmenu={contextMenu}
  onclickcapture={swallowClick}
>
  <time class="when" datetime={new Date(m.created_at).toISOString()} title={fullDate(m.created_at)}>{clock}</time>
  <div class="mark-col">
    <span class="mark" role="img" aria-label={tone ? t(`tone.${tone}`) : t("tone.none")}>
      {#if tone}<Icon name={TONE_ICON[tone]} size={18} />{:else}<span class="dot"></span>{/if}
    </span>
  </div>
  <div class="body">
    <div class="head">
      {#if m.title}
        <h3 class="title">{m.title}</h3>
      {:else if m.author_name || hasAvatar}
        <span class="title from">{@render sender()}</span>
      {/if}
      {#if card}<span class="tone-label">{toneText}</span>{/if}
      {#if m.priority === "silent"}<span class="quiet-label">{t("message.silent")}</span>{/if}
      {#if tmode && !m.superseded_by}<span class="thread-mode" title={tinfo.hint}
          ><Icon name={tinfo.icon} size={14} /><span class="sr-only">{tinfo.hint}</span></span
        >{/if}
      {#if resolvedAt}<span class="resolved" title={t("message.resolvedOn", { date: fullDate(resolvedAt) })}
          ><Icon name="check" size={13} />{t("message.resolved")}</span
        >{/if}
      <!-- After the other labels, not in the corner: the hover actions sit
           there. -->
      {#if todoAt}
        {#if readonly}
          <span class="todo-tag"><Icon name="bookmark" size={13} />{t("message.todo")}</span>
        {:else}
          <button class="todo-tag" onclick={toggleTodo} title={t("message.todoOn", { date: fullDate(todoAt) })}
            ><Icon name="bookmark" size={13} />{t("message.todo")}</button
          >
        {/if}
      {/if}
      <span class="head-end">
        <time class="when-inline" datetime={new Date(m.created_at).toISOString()} title={fullDate(m.created_at)}>{clock}</time>
      </span>
    </div>
    {#if m.title && (m.author_name || hasAvatar)}
      <div class="from">{@render sender()}</div>
    {/if}
    {#if m.content}
      <Content text={m.content} format={m.content_format} />
    {/if}
    {#each m.embeds ?? [] as e, i (i)}
      <Embed embed={e} />
    {/each}
    {#if m.actions?.length}<MessageActions id={m.id} actions={m.actions} {readonly} />{/if}
    {@render footer?.()}
  </div>

  {#if !readonly || clickUrl}
    <div class="actions" role="toolbar" aria-label={t("message.actions")}>
      {#if clickUrl}
        <a class="act" href={clickUrl} target="_blank" rel="noopener noreferrer" title={t("message.open", { url: clickUrl })}>
          <Icon name="external" size={16} />
        </a>
      {/if}
      {#if !readonly}
        {#if confirming}
          <button class="act confirm" onclick={() => app.deleteMessage(m.id)}>{t("message.deleteAsk")}</button>
          <button class="act" onclick={() => (confirming = false)}>{t("common.cancel")}</button>
        {:else}
          {#if m.thread_key}
            <button
              class="act"
              class:on={!!tmode}
              onclick={openModeMenu}
              title={t("thread.notifications.current", { mode: tinfo.label.toLowerCase() })}
              aria-label={t("thread.notifications.current", { mode: tinfo.label.toLowerCase() })}
              aria-haspopup="menu"
            >
              <Icon name={tinfo.icon} size={16} />
            </button>
          {/if}
          <button
            class="act"
            class:on={!!todoAt}
            onclick={toggleTodo}
            title={todoAt ? t("message.todo.remove") : t("message.todo.add")}
            aria-label={todoAt ? t("message.todo.remove") : t("message.todo.add")}
          >
            <Icon name="bookmark" size={16} />
          </button>
          {#if problem}
            <button
              class="act"
              onclick={() => app.resolve(m.id, !resolvedAt)}
              title={resolvedAt ? t("home.reopen") : t("home.resolve.title")}
              aria-label={resolvedAt ? t("home.reopen") : t("home.resolve.title")}
            >
              <Icon name={resolvedAt ? "reopen" : "check"} size={16} />
            </button>
          {/if}
          <button class="act" onclick={() => app.markUnread(m)} title={t("message.markUnread")} aria-label={t("message.markUnread")}>
            <Icon name="unread" size={16} />
          </button>
          <button class="act danger" onclick={() => (confirming = true)} title={t("message.delete")} aria-label={t("message.delete")}>
            <Icon name="trash" size={16} />
          </button>
        {/if}
      {/if}
      {#if !confirming}
        <button
          class="act"
          class:copied={moreCopied}
          onclick={openMoreMenu}
          title={moreCopied ? t("common.copied") : t("message.more")}
          aria-label={moreCopied ? t("common.copied") : t("message.more")}
          aria-haspopup="menu"
        >
          <Icon name={moreCopied ? "check" : "more"} size={16} />
        </button>
      {/if}
    </div>
  {/if}
</article>

{#if sheet}
  <div class="backdrop" role="presentation" onclick={closeSheet}></div>
  <div class="sheet" role="dialog" aria-modal="true" aria-label={t("message.actions")}>
    <span class="handle" aria-hidden="true"></span>
    <div class="sheet-head">
      <p class="sheet-title">{m.title || m.author_name || shortDate(m.created_at)}</p>
      <p class="sheet-meta">{#if sheetChannel}{sheetChannel.name} · {/if}{shortDate(m.created_at)}</p>
    </div>
    {#if !readonly}
      <button
        class="sheet-btn"
        onclick={() => {
          closeSheet();
          toggleTodo();
        }}><Icon name="bookmark" />{todoAt ? t("message.todo.remove") : t("message.todo.add")}</button
      >
      {#if problem}
        <button
          class="sheet-btn"
          onclick={() => {
            closeSheet();
            void app.resolve(m.id, !resolvedAt);
          }}
          ><Icon name={resolvedAt ? "reopen" : "check"} />{resolvedAt ? t("home.reopen") : t("home.resolve.title")}</button
        >
      {/if}
      {#if m.thread_key}
        <button
          class="sheet-btn"
          onclick={() => {
            closeSheet();
            modeMenu = { x: 0, y: 0, sheet: true };
          }}><Icon name={tinfo.icon} />{t("thread.notifications")}<span class="sheet-value">{tinfo.label}<Icon name="forward" size={16} /></span></button
        >
      {/if}
      <button
        class="sheet-btn"
        onclick={() => {
          closeSheet();
          void app.markUnread(m);
        }}><Icon name="unread" />{t("message.markUnread")}</button
      >
    {/if}
    <button class="sheet-btn" onclick={() => copy("text")}
      ><Icon name="copy" />{copied === "text" ? t("common.copied") : t("message.copyText")}</button
    >
    <button class="sheet-btn" onclick={() => copy("json")}
      ><Icon name="braces" />{copied === "json" ? t("common.copied") : t("message.copyJson")}</button
    >
    {#if clickUrl}
      <a class="sheet-btn" href={clickUrl} target="_blank" rel="noopener noreferrer" onclick={closeSheet}>
        <Icon name="external" />{t("message.openLink")}
      </a>
    {/if}
    {#if !readonly}
      <div class="sheet-sep" role="separator"></div>
      {#if confirming}
        <button class="sheet-btn confirm" onclick={() => app.deleteMessage(m.id)}>
          <Icon name="trash" />{t("message.confirmDelete")}
        </button>
      {:else}
        <button class="sheet-btn danger" onclick={() => (confirming = true)}><Icon name="trash" />{t("common.delete")}</button>
      {/if}
    {/if}
  </div>
{/if}

{#if modeMenu}
  <ContextMenu
    {...modeMenu}
    title={t("thread.notifications.all")}
    items={threadModeItems(tmode, setMode)}
    close={() => (modeMenu = null)}
  />
{/if}

{#if moreMenu}
  <ContextMenu {...moreMenu} items={moreItems} close={() => (moreMenu = null)} />
{/if}

<svelte:window onkeydown={(e) => sheet && e.key === "Escape" && closeSheet()} />

<style>
  /* A message on the channel's rail: its time, its tone's icon on a line
     that links the messages, then its text. Errors, warnings and urgent
     messages are tinted cards. Narrow (phone, thread panel): no time
     column, the time at the end of the title's line. */
  .message {
    --tone: var(--text-muted);
    position: relative;
    display: grid;
    grid-template-columns: 56px 36px minmax(0, 1fr);
    /* --density: Réglages → Apparence (compact, normal, aéré). */
    padding-bottom: calc(20px * var(--density, 1));
  }
  .message[data-tone="success"] {
    --tone: var(--tone-success);
  }
  .message[data-tone="info"] {
    --tone: var(--tone-info);
  }
  .message[data-tone="warning"] {
    --tone: var(--tone-warning);
  }
  .message[data-tone="error"] {
    --tone: var(--tone-error);
  }
  .when {
    padding-top: 2px;
    font-size: 0.75rem;
    line-height: 1.375rem;
    color: var(--text-muted);
  }
  .card .when {
    padding-top: 14px;
  }
  .when-inline {
    display: none;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  /* The rail: a line through the column, the icon over it. */
  .mark-col {
    position: relative;
    display: flex;
    justify-content: center;
  }
  /* Down through the space under the message, to the next one's icon. */
  .mark-col::before {
    content: "";
    position: absolute;
    top: 0;
    bottom: calc(-20px * var(--density, 1));
    left: calc(50% - 1px);
    width: 2px;
    background: var(--border);
  }
  /* The icon cuts the line just around itself: a 22 px disc, centred on
     the title's line (14 px around a dot). */
  .mark {
    position: relative;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    margin-top: var(--mark-top);
    border-radius: 50%;
    background: var(--rail-bg, var(--bg));
    color: var(--tone);
  }
  .mark:has(.dot) {
    width: 14px;
    height: 14px;
  }
  /* Where the icon starts: in a card, after its border, its padding
     (density) and half the title's line. */
  .message {
    --mark-top: 2px;
  }
  .message:has(.dot) {
    --mark-top: 6px;
  }
  .message.card {
    --mark-top: calc(9px + 6px * var(--density, 1));
  }
  .message.card:has(.dot) {
    --mark-top: calc(13px + 6px * var(--density, 1));
  }
  /* The last message: the line ends at its icon, nothing follows. */
  .message:last-of-type .mark-col::before {
    bottom: auto;
    height: var(--mark-top);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--text-muted);
  }
  .body {
    min-width: 0;
    margin-left: 8px;
    padding: 2px 16px 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .card .body {
    padding: calc(8px + 6px * var(--density, 1)) 16px;
    gap: 8px;
    border: 1px solid color-mix(in srgb, var(--tone) 35%, transparent);
    border-radius: 10px;
    background: color-mix(in srgb, var(--tone) 7%, var(--bg));
  }
  /* A silent message reads as secondary. */
  .message.silent .body,
  .message.silent .title {
    color: var(--text-muted);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 10px;
    min-height: 22px;
  }
  .title {
    margin: 0;
    min-width: 0;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
    overflow-wrap: anywhere;
  }
  .title.from {
    font-size: inherit;
    line-height: inherit;
  }
  .tone-label {
    color: var(--tone);
    font-weight: 550;
  }
  .quiet-label {
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .thread-mode {
    display: inline-flex;
    color: var(--text-muted);
  }
  .head-end {
    margin-left: auto;
    display: inline-flex;
    align-items: center;
    gap: 10px;
  }
  .head-end:empty {
    display: none;
  }
  .from {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    color: var(--text-muted);
  }
  .author {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .title.from .author {
    color: var(--text-strong);
    font-weight: 550;
  }
  .avatar {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 5px;
    overflow: hidden;
    background: var(--bg-raised);
  }
  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .avatar .emoji {
    font-size: 0.8125rem;
    line-height: 1;
  }
  .avatar .initial.glyph {
    display: grid;
    font-size: 0.8125rem;
    text-box: normal;
    translate: none;
  }
  .avatar .logo {
    display: grid;
    place-items: center;
    width: 100%;
    height: 100%;
    padding: 2px;
    font-size: 14px;
  }
  .avatar:has(.initial) {
    background: hsl(var(--hue) 45% 42%);
  }
  .avatar .initial {
    color: #fff;
    font-weight: 700;
    font-size: 0.6875rem;
    line-height: 1;
    text-box: trim-both cap alphabetic;
  }
  @supports not (text-box: trim-both cap alphabetic) {
    .avatar .initial {
      translate: 0 -0.03em;
    }
  }
  /* "À traiter": a tag, not a button (a click takes it off). */
  .todo-tag {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 10px;
    border: 1px solid color-mix(in srgb, var(--accent) 60%, transparent);
    border-radius: 6px;
    background: color-mix(in srgb, var(--accent) 10%, transparent);
    color: var(--accent);
    font: inherit;
    font-size: 0.75rem;
    font-weight: 550;
  }
  button.todo-tag {
    cursor: pointer;
  }
  button.todo-tag:hover {
    background: color-mix(in srgb, var(--accent) 18%, transparent);
  }
  .resolved {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 22px;
    padding: 0 8px;
    border: 1px solid color-mix(in srgb, var(--tone-success) 50%, transparent);
    border-radius: 6px;
    color: var(--tone-success);
    font-size: 0.75rem;
    font-weight: 550;
  }

  @container (max-width: 560px) {
    .message {
      grid-template-columns: 26px minmax(0, 1fr);
    }
    .when {
      display: none;
    }
    /* Pinned at the end of the title's first line, wherever the tags
       wrap. */
    .head {
      position: relative;
      padding-right: 44px;
    }
    .when-inline {
      display: block;
      position: absolute;
      top: 0;
      right: 0;
      line-height: 1.375rem;
    }
    /* The time ends where a card's does: its border and its padding. */
    .body {
      padding-right: 15px;
      padding-left: 0;
    }
    .card .body {
      padding: 12px 14px;
    }
    .message.card {
      --mark-top: 13px;
    }
    .message.card:has(.dot) {
      --mark-top: 17px;
    }
  }

  /* A message on its own: the narrow layout, without the rail. */
  .message.alone {
    grid-template-columns: minmax(0, 1fr);
    padding-bottom: 0;
  }
  .alone .mark-col {
    display: none;
  }
  .alone .when {
    display: none;
  }
  .alone .head {
    position: relative;
    padding-right: 44px;
  }
  .alone .when-inline {
    display: block;
    position: absolute;
    top: 0;
    right: 0;
    line-height: 1.375rem;
  }
  .alone .body {
    margin-left: 0;
    padding: 0;
  }
  .message.alone.card .body {
    padding: 12px 14px;
  }

  /* Mouse: floating bar on hover, at the top right corner. */
  .actions {
    position: absolute;
    top: -14px;
    right: 10px;
    z-index: 1;
    display: flex;
    gap: 2px;
    padding: 3px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-raised);
    box-shadow: var(--shadow-over);
    visibility: hidden;
  }
  .message:hover .actions,
  .actions:focus-within {
    visibility: visible;
  }
  .act {
    display: grid;
    place-items: center;
    min-width: 28px;
    height: 28px;
    padding: 0 6px;
    border-radius: 6px;
    color: var(--text);
    font-size: 0.75rem;
  }
  .act:hover {
    background: var(--bg-hover);
    color: var(--text-strong);
    text-decoration: none;
  }
  .act.on {
    color: var(--text-strong);
  }
  .act.copied {
    color: var(--ok);
  }
  .act.danger:hover {
    color: var(--danger);
  }
  .act.confirm {
    background: var(--danger);
    color: var(--on-danger);
    font-weight: 550;
  }

  /* Touch: no bar (long press opens the sheet), no text selection nor
     system menu on a long press. */
  @media (hover: none) {
    .actions {
      display: none;
    }
    .message {
      -webkit-touch-callout: none;
      user-select: none;
    }
  }

  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 20;
    background: rgb(0 0 0 / 0.45);
  }
  /* Touch: the actions in a sheet from the bottom, like the menus. */
  .sheet {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 21;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 8px 10px calc(12px + env(safe-area-inset-bottom));
    border-top: 1px solid var(--border-over);
    border-radius: 16px 16px 0 0;
    background: var(--bg-over);
    box-shadow: var(--shadow-over);
  }
  .handle {
    display: block;
    width: 36px;
    height: 4px;
    margin: 0 auto 10px;
    border-radius: 2px;
    background: var(--border-over);
  }
  .sheet-head {
    margin: 0 12px 8px;
    min-width: 0;
  }
  .sheet-title {
    margin: 0;
    font-weight: 600;
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sheet-meta {
    margin: 2px 0 0;
    font-size: 0.8125rem;
    color: var(--text-muted);
  }
  .sheet-btn {
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 48px;
    padding: 0 12px;
    border-radius: 10px;
    color: var(--text-strong);
    font-size: 1rem;
    text-align: left;
  }
  .sheet-btn :global(svg) {
    flex: none;
    color: var(--text-muted);
  }
  .sheet-value {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    margin-left: auto;
    color: var(--text-muted);
    font-size: 0.9rem;
  }
  .sheet-btn:active {
    background: var(--bg-hover);
  }
  .sheet-btn:hover {
    text-decoration: none;
  }
  .sheet-sep {
    height: 1px;
    margin: 6px 4px;
    background: var(--border);
  }
  .sheet-btn.danger,
  .sheet-btn.danger :global(svg) {
    color: var(--danger);
  }
  .sheet-btn.confirm {
    background: var(--danger);
    color: var(--on-danger);
    font-weight: 600;
  }
  .sheet-btn.confirm :global(svg) {
    color: var(--on-danger);
  }
</style>
