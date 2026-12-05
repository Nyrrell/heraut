<script lang="ts">
  import IconGlyph from "./IconGlyph.svelte";
  import { isMono, parseIcon } from "../lib/icons";
  import { app } from "../lib/app.svelte";
  import { localImage, safeUrl } from "../lib/embed";
  import { fullDate, shortDate } from "../lib/format";
  import type { Message } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import Content from "./Content.svelte";
  import Embed from "./Embed.svelte";
  import MessageActions from "./MessageActions.svelte";
  import Icon from "./Icon.svelte";
  import ContextMenu from "./ContextMenu.svelte";
  import { threadMode } from "../lib/model";
  import { threadModeInfo, threadModeItems } from "../lib/threadmode";
  import type { Snippet } from "svelte";

  // readonly hides the actions (demo page). footer goes under the
  // message, inside its block (the button of its thread).
  let {
    message: m,
    readonly = false,
    footer,
  }: { message: Message; readonly?: boolean; footer?: Snippet } = $props();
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

  const priorityLabel = $derived({ urgent: t("common.urgent"), silent: t("message.silent"), normal: "" });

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
  let sheet = $state(false);
  let copied = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let origin = { x: 0, y: 0 };
  // The click that ends a long press must not follow a link.
  let swallow = false;

  function openSheet() {
    cancel();
    confirming = false;
    copied = false;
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
  async function copy() {
    const text = [m.title, m.content, ...(m.embeds ?? []).flatMap((e) => [e.title, e.description])]
      .filter(Boolean)
      .join("\n");
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
      setTimeout(closeSheet, 600);
    } catch {
      copied = false;
    }
  }
</script>

<!-- Actions: a floating bar on hover (mouse), a sheet after a long
     press (touch). -->
<article
  class="message {m.priority}"
  class:toned={!!m.tone || m.priority === "urgent"}
  class:threaded={!!footer}
  data-tone={m.tone}
  id="m{m.id}"
  onpointerdown={down}
  onpointermove={move}
  onpointerup={cancel}
  onpointercancel={cancel}
  oncontextmenu={contextMenu}
  onclickcapture={swallowClick}
>
  {#if hasAvatar}
    <span class="avatar" style:--hue={hue} title={m.author_name}>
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
  <div class="body">
    <div class="head">
      {#if m.author_name || m.title}
        <span class="who">
          {#if m.author_name}<span class="author">{m.author_name}</span>{/if}
          {#if m.title}<span class="title">{m.title}</span>{/if}
        </span>
      {/if}
      <span class="meta">
        {#if m.priority !== "normal"}<span class="priority">{priorityLabel[m.priority]}</span>{/if}
        {#if tmode && !m.superseded_by}<span class="thread-mode" title={tinfo.hint} aria-label={tinfo.hint}
            ><Icon name={tinfo.icon} size={13} /></span
          >{/if}
        {#if todoAt}
          {#if readonly}
            <span class="todo-tag"><Icon name="bookmark" size={12} />{t("message.todo")}</span>
          {:else}
            <button class="todo-tag" onclick={toggleTodo} title={t("message.todoOn", { date: fullDate(todoAt) })}
              ><Icon name="bookmark" size={12} />{t("message.todo")}</button
            >
          {/if}
        {/if}
        {#if resolvedAt}<span class="resolved" title={t("message.resolvedOn", { date: fullDate(resolvedAt) })}
            ><Icon name="check" size={12} />{t("message.resolved")}</span
          >{/if}
        <time datetime={new Date(m.created_at).toISOString()} title={fullDate(m.created_at)}>{shortDate(m.created_at)}</time>
      </span>
    </div>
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
    </div>
  {/if}
</article>

{#if sheet}
  <div class="backdrop" role="presentation" onclick={closeSheet}></div>
  <div class="sheet" role="dialog" aria-modal="true" aria-label={t("message.actions")}>
    <p class="sheet-title">{m.title || m.author_name || shortDate(m.created_at)}</p>
    {#if clickUrl}
      <a class="sheet-btn" href={clickUrl} target="_blank" rel="noopener noreferrer" onclick={closeSheet}>
        <Icon name="external" />{t("message.openLink")}
      </a>
    {/if}
    <button class="sheet-btn" onclick={copy}><Icon name="copy" />{copied ? t("common.copied") : t("message.copyText")}</button>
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
      {#if confirming}
        <button class="sheet-btn confirm" onclick={() => app.deleteMessage(m.id)}>
          <Icon name="trash" />{t("message.confirmDelete")}
        </button>
      {:else}
        <button class="sheet-btn danger" onclick={() => (confirming = true)}><Icon name="trash" />{t("common.delete")}</button>
      {/if}
    {/if}
    <button class="sheet-btn cancel" onclick={closeSheet}>{t("common.cancel")}</button>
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

<svelte:window onkeydown={(e) => sheet && e.key === "Escape" && closeSheet()} />

<style>
  /* Each message is a block separated from the previous one by a thin
     line (not after a day or "new" separator, see ChannelView). */
  .message {
    position: relative;
    /* --density: Réglages → Apparence (compact, normal, aéré). */
    padding: calc(0.6rem * var(--density, 1)) 1rem calc(0.65rem * var(--density, 1)) calc(1rem - 3px);
    border-left: 3px solid transparent;
    border-top: 1px solid var(--separator);
  }
  .message:hover {
    background: var(--bg-hover);
  }
  /* With an avatar: a column on the left, as in a chat. */
  .message:has(> .avatar) {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    column-gap: 0.75rem;
  }
  .body {
    min-width: 0;
  }
  /* A thread: a line from the avatar down to its button (ThreadSummary,
     about 32px high, at the bottom of the block). */
  .message.threaded:has(> .avatar)::after {
    content: "";
    position: absolute;
    left: calc(1rem - 3px + 17px);
    top: calc(0.6rem * var(--density, 1) + 0.1rem + 36px + 4px);
    bottom: calc(0.65rem * var(--density, 1) + 15px);
    width: calc(19px + 0.75rem - 6px);
    border-left: 2px solid var(--thread-line);
    border-bottom: 2px solid var(--thread-line);
    border-bottom-left-radius: 10px;
    pointer-events: none;
  }
  .message.threaded {
    --thread-line: color-mix(in srgb, var(--tone, var(--accent)) 55%, var(--border));
  }
  .avatar {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    margin-top: 0.1rem;
    border-radius: 50%;
    overflow: hidden;
    background: var(--bg-deep);
  }
  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .avatar .emoji {
    font-size: 1.25rem;
    line-height: 1;
  }
  .avatar .initial.glyph {
    display: grid;
    font-size: 1.25rem;
    text-box: normal;
    translate: none;
  }
  .avatar .logo {
    display: grid;
    place-items: center;
    width: 100%;
    height: 100%;
    padding: 5px;
    font-size: 23px;
  }
  .avatar:has(.initial) {
    background: hsl(var(--hue) 45% 42%);
  }
  .avatar .initial {
    color: #fff;
    font-weight: 700;
    font-size: 0.95rem;
    /* Centre the capitals, not the line box: it leaves more room under
       the baseline than above the capitals, so they sat a bit low. */
    line-height: 1;
    text-box: trim-both cap alphabetic;
  }
  /* Without text-box (Firefox): the same shift, measured on Noto Sans. */
  @supports not (text-box: trim-both cap alphabetic) {
    .avatar .initial {
      translate: 0 -0.03em;
    }
  }
  /* Tint: chosen by the sender (tone), red by default for urgent. A
     tinted message stands a little apart from its neighbours: a run of
     them does not merge into one block of colour. Réglages → Apparence
     can join them again, or make cards of them. */
  .message.toned {
    --tone: var(--tone-error);
    margin: 0.3rem 0;
    border-top-color: transparent;
    border-left-color: var(--tone);
    background: color-mix(in srgb, var(--tone) 7%, transparent);
  }
  :global(:root[data-tinted="flush"]) .message.toned {
    margin: 0;
    border-top-color: var(--separator);
  }
  :global(:root[data-tinted="cards"]) .message.toned {
    margin: 0.3rem 0.5rem;
    border-radius: 4px;
  }
  .message.toned:hover {
    background: color-mix(in srgb, var(--tone) 12%, transparent);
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
  .message.silent {
    opacity: 0.85;
  }
  .head {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
    margin-bottom: 0.1rem;
  }
  /* A long title wraps; the badge and the time stay on its first line. */
  .who {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .meta {
    display: inline-flex;
    align-items: baseline;
    gap: 0.5rem;
    flex: none;
    white-space: nowrap;
  }
  .author,
  .title {
    font-weight: 600;
    color: var(--text-strong);
  }
  .author + .title {
    margin-left: 0.4rem;
    font-weight: 500;
    color: var(--text);
  }
  /* The badges: the same box, centred on the line (an icon has no
     baseline to align on). */
  .priority,
  .thread-mode {
    align-self: center;
    display: inline-flex;
    color: var(--text-muted);
  }
  .resolved {
    align-self: center;
    display: inline-flex;
    align-items: center;
    height: 1.05rem;
    line-height: 1;
  }
  .priority {
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    padding: 0 0.35rem;
    border-radius: 3px;
    background: var(--bg-deep);
    color: var(--text-muted);
  }
  .urgent .priority {
    background: var(--tone-error);
    color: var(--on-tone);
  }
  time {
    font-size: 0.75rem;
    color: var(--text-faint);
  }
  .todo-tag {
    align-self: center;
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    height: 1.05rem;
    padding: 0 0.4rem;
    border: 0;
    border-radius: 999px;
    background: color-mix(in srgb, var(--accent) 20%, transparent);
    color: var(--text-strong);
    font: inherit;
    font-size: 0.7rem;
    font-weight: 700;
    line-height: 1;
  }
  button.todo-tag {
    cursor: pointer;
  }
  button.todo-tag:hover {
    background: color-mix(in srgb, var(--accent) 35%, transparent);
  }
  .resolved {
    gap: 0.2rem;
    padding: 0 0.4rem;
    border-radius: 999px;
    background: color-mix(in srgb, var(--tone-success) 18%, transparent);
    color: var(--tone-success);
    font-size: 0.7rem;
    font-weight: 700;
  }

  /* Mouse: floating bar on hover, inside the top right corner. */
  .actions {
    position: absolute;
    top: 0.4rem;
    right: 0.75rem;
    z-index: 1;
    display: flex;
    gap: 2px;
    padding: 2px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg-side);
    box-shadow: 0 2px 6px rgb(0 0 0 / 0.25);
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
    padding: 0 0.4rem;
    border-radius: 4px;
    color: var(--text-muted);
    font-size: 0.8rem;
  }
  .act:hover {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .act.on {
    color: var(--text);
  }
  .act.danger:hover {
    color: var(--danger);
  }
  .act.confirm {
    background: var(--danger);
    color: var(--on-danger);
    font-weight: 600;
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
  .sheet {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 21;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 0.75rem 0.75rem calc(0.75rem + env(safe-area-inset-bottom));
    border-radius: 14px 14px 0 0;
    background: var(--bg-side);
    box-shadow: 0 -4px 16px rgb(0 0 0 / 0.3);
  }
  .sheet-title {
    margin: 0 0.5rem 0.5rem;
    font-size: 0.85rem;
    color: var(--text-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sheet-btn {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.8rem 0.75rem;
    border-radius: 8px;
    color: var(--text-strong);
    font-size: 1rem;
    text-align: left;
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
  .sheet-btn.danger {
    color: var(--danger);
  }
  .sheet-btn.confirm {
    background: var(--danger);
    color: var(--on-danger);
    font-weight: 600;
  }
  .sheet-btn.cancel {
    justify-content: center;
    margin-top: 0.25rem;
    color: var(--text-muted);
  }
</style>
