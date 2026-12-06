<script lang="ts">
  // The home page: what went quiet, what went wrong in the last day, and
  // what is left to read. On a computer it is what opens; on a phone the
  // summary card at the top of the channel list leads to it.
  import IconGlyph from "./IconGlyph.svelte";
  import EmptyState from "./EmptyState.svelte";
  import Icon from "./Icon.svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { channelColor, duration } from "../lib/format";
  import { home } from "../lib/home.svelte";
  import { quietText, severity, summary } from "../lib/home";
  import { t } from "../lib/i18n.svelte";
  import { dateFormat } from "../lib/format";
  import { channelById, effectiveMode, levelLabel } from "../lib/model";
  import { channelPath } from "../lib/router";
  import type { ChannelState, Message, Quiet } from "../lib/types";

  const data = $derived(home.data);
  const chan = (id: number) => channelById(app.state, id);

  // Put aside by hand; one taken back here leaves at once.
  const todo = $derived((data?.todo ?? []).filter((m) => chan(m.channel_id) && app.todos[m.id] !== null));
  const quiet = $derived((data?.quiet ?? []).filter((q) => chan(q.channel_id)));
  const open = $derived((data?.problems ?? []).filter((p) => !p.resolved && chan(p.message.channel_id)));
  const resolved = $derived((data?.problems ?? []).filter((p) => p.resolved && chan(p.message.channel_id)));
  // Unread: as in the list, muted channels left out.
  const unread = $derived(
    (data?.unread ?? []).filter((g) => {
      const ch = chan(g.channel_id);
      return ch && ch.unread > 0 && effectiveMode(app.state, ch) !== "mute";
    }),
  );
  // The latest messages, read or not: the page is not empty when all is
  // well. Muted channels left out, as for the unread.
  const RECENT = 10;
  const recent = $derived(
    (data?.recent ?? [])
      .filter((m) => {
        const ch = chan(m.channel_id);
        return ch && effectiveMode(app.state, ch) !== "mute";
      })
      .slice(0, RECENT),
  );
  const unreadTotal = $derived(unread.reduce((n, g) => n + (chan(g.channel_id)?.unread ?? 0), 0));
  let showResolved = $state(false);
  // The five latest problems; a line unfolds the others.
  const FEW = 5;
  let allProblems = $state(false);
  const openShown = $derived(allProblems ? open : open.slice(0, FEW));
  // The line's icon: the worst of the problems it hides.
  const hiddenLevel = $derived(open.slice(FEW).some((p) => severity(p).level === "danger") ? "danger" : "warn");

  // A short time for the previews: 06:22, hier 22:16, 24 nov.
  function when(ms: number): string {
    const d = new Date(ms);
    const now = new Date();
    const hm = dateFormat({ hour: "2-digit", minute: "2-digit" }).format(d);
    if (d.toDateString() === now.toDateString()) return hm;
    const y = new Date(now);
    y.setDate(now.getDate() - 1);
    if (d.toDateString() === y.toDateString()) return t("home.yesterday", { time: hm });
    return dateFormat({ day: "numeric", month: "short" }).format(d);
  }

  // The summary in the header: open errors and warnings, unread messages.
  const errors = $derived(open.filter((p) => severity(p).level === "danger").length);
  const warnings = $derived(open.filter((p) => severity(p).level === "warn").length);
  const TONE_ICON = { error: "toneError", warning: "toneWarning", success: "toneSuccess", info: "toneInfo" } as const;
  const LEVEL_ICON = { danger: "toneError", warn: "toneWarning" } as const;
  function toneOf(m: Message): keyof typeof TONE_ICON | null {
    return m.tone ?? (m.priority === "urgent" ? "error" : null);
  }

  const today = $derived(dateFormat({ weekday: "long", day: "numeric", month: "long" }).format(new Date()));

  function messagePath(m: Message): string {
    const ch = chan(m.channel_id);
    return ch ? `/c/${ch.slug}/m/${m.id}` : "/";
  }
  function follow(e: MouseEvent, path: string) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.navigate(path);
  }

  let ignoreError = $state("");
  async function ignore(q: Quiet) {
    try {
      await api.setExpectation(q.channel_id, q.thread_key ?? "", "none");
      home.refresh(0);
    } catch (e) {
      ignoreError = app.failed(e);
      setTimeout(() => (ignoreError = ""), 5000);
    }
  }
  async function resolve(id: number, resolved: boolean) {
    await app.resolve(id, resolved);
    home.refresh(0);
  }
  function readAll(ch: ChannelState) {
    void app.markRead(ch);
  }
</script>

<div class="home">
  <header>
    <button class="back" onclick={() => app.go(null)} aria-label={t("settings.back")}>
      <Icon name="back" size={22} />
    </button>
    <h1>{t("sidebar.home")}</h1>
    <span class="date">{today}</span>
    {#if data}
      <p class="chips">
        {#if errors > 0}<span class="pill danger">{t("summary.errors", { count: errors })}</span>{/if}
        {#if warnings > 0}<span class="pill warn">{t("summary.warnings", { count: warnings })}</span>{/if}
        {#if unreadTotal > 0}<span class="pill">{t("badge.unread", { count: unreadTotal })}</span>{/if}
      </p>
    {/if}
  </header>

  <div class="content">
    {#if !data && (app.link === "offline" || (app.link !== "live" && home.failed))}
      <EmptyState title={t("offline.notLoaded")}>
        {#snippet icon()}<Icon name="home" />{/snippet}
        {#snippet hint()}{t("offline.home")}{/snippet}
      </EmptyState>
    {:else if !data}
      <p class="muted">{t("common.loading")}</p>
    {:else}
      {#if todo.length > 0}
        <section>
          <h2>{t("home.todo.title")} <span class="sub">{todo.length}</span></h2>
          <ul class="card">
            {#each todo as m (m.id)}
              {@const ch = chan(m.channel_id)!}
              {@const tone = toneOf(m)}
              <li class="row">
                <span class="lead todo" aria-hidden="true"><Icon name="bookmark" size={18} /></span>
                <a class="main" href={messagePath(m)} onclick={(e) => follow(e, messagePath(m))}>
                  <span class="title">{summary(m)}</span>
                  <span class="meta"
                    ><span class="ch-glyph" style:color={channelColor(ch.color, "inherit")}><IconGlyph icon={ch.icon} fallback="#" /></span> {ch.name} · {when(m.created_at)}{#if tone}{" · "}<span class="tone-{tone}"
                        >{t(`tone.${tone}`)}</span
                      >{/if}</span
                  >
                </a>
                <button class="act ok" onclick={() => app.setTodo(m.id, false)} title={t("home.todo.done.title")} aria-label={t("home.todo.done")}
                  ><Icon name="bookmarkOff" size={16} /><span class="act-label">{t("home.todo.done")}</span></button
                >
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      <div class="top">
        <section>
          <h2>{t("home.problems.title")} <span class="sub">24 h</span></h2>
          {#if open.length === 0 && resolved.length === 0}
            <p class="calm">{t("home.problems.none")}</p>
          {:else}
            <ul class="card">
              {#if open.length === 0}<li class="row calm-row">{t("home.problems.none")}</li>{/if}
              {#each openShown as p (p.message.id)}
                {@const ch = chan(p.message.channel_id)!}
                {@const sev = severity(p)}
                <li class="row">
                  <span class="lead {sev.level}" aria-hidden="true"><Icon name={LEVEL_ICON[sev.level]} size={18} /></span>
                  <a class="main" href={messagePath(p.message)} onclick={(e) => follow(e, messagePath(p.message))}>
                    <span class="title">{summary(p.message)}</span>
                    <span class="meta"><span class="ch-glyph" style:color={channelColor(ch.color, "inherit")}><IconGlyph icon={ch.icon} fallback="#" /></span> {ch.name} · {when(p.message.created_at)} · {sev.label}</span>
                  </a>
                  <button class="act ok" onclick={() => resolve(p.message.id, true)} title={t("home.resolve.title")} aria-label={t("home.resolve")}
                    ><Icon name="check" size={16} /><span class="act-label">{t("home.resolve")}</span></button
                  >
                </li>
              {/each}
              {#if open.length > FEW}
                <li class="resolved-item">
                  <!-- Built like the resolved incidents' line below. -->
                  <button class="resolved-toggle more-problems" aria-expanded={allProblems} onclick={() => (allProblems = !allProblems)}>
                    <span class="check {hiddenLevel}" aria-hidden="true"><Icon name={LEVEL_ICON[hiddenLevel]} size={18} /></span>
                    {allProblems ? t("home.problems.less") : t("home.problems.more", { count: open.length - FEW })}
                    <span class="chevron" class:open={allProblems}><Icon name="chevron" size={14} /></span>
                  </button>
                </li>
              {/if}
              {#if resolved.length > 0}
                <li class="resolved-item">
                  <button class="resolved-toggle" aria-expanded={showResolved} onclick={() => (showResolved = !showResolved)}>
                    <span class="check" aria-hidden="true"><Icon name="check" size={16} /></span>
                    {t("home.resolved.count", { count: resolved.length })}
                    <span class="chevron" class:open={showResolved}><Icon name="chevron" size={14} /></span>
                  </button>
                  {#if showResolved}
                    <ul class="resolved">
                      {#each resolved as p (p.message.id)}
                        {@const ch = chan(p.message.channel_id)!}
                        <li class="row">
                          <span class="lead ok" aria-hidden="true"><Icon name="toneSuccess" size={18} /></span>
                          <a class="main" href={messagePath(p.message)} onclick={(e) => follow(e, messagePath(p.message))}>
                            <span class="title">{summary(p.message)}</span>
                            <span class="meta"
                              ><span class="ch-glyph" style:color={channelColor(ch.color, "inherit")}><IconGlyph icon={ch.icon} fallback="#" /></span> {ch.name} · {when(p.message.created_at)} · {p.manual
                                ? p.outage_ms != null
                                  ? t("home.resolved.manualAfter", { duration: duration(p.outage_ms) })
                                  : t("home.resolved.manual")
                                : p.outage_ms != null
                                  ? t("home.resolved.recovered", { duration: duration(p.outage_ms) })
                                  : t("home.resolved.plain")}</span
                            >
                          </a>
                          {#if p.manual}
                            <button class="link-btn" onclick={() => resolve(p.message.id, false)}>{t("home.reopen")}</button>
                          {/if}
                        </li>
                      {/each}
                    </ul>
                  {/if}
                </li>
              {/if}
            </ul>
          {/if}
        </section>

        <section>
          <h2>{t("home.quiet.title")}</h2>
          {#if ignoreError}<p class="form-error" role="alert">{ignoreError}</p>{/if}
          {#if quiet.length === 0}
            <p class="calm">{t("home.quiet.none")}</p>
          {:else}
            <ul class="card">
              {#each quiet as q (q.channel_id + "/" + (q.thread_key ?? ""))}
                {@const ch = chan(q.channel_id)!}
                <li class="row">
                  <span class="lead quiet" aria-hidden="true"><Icon name="clock" size={18} /></span>
                  <a class="main" href={channelPath(ch.slug)} onclick={(e) => follow(e, channelPath(ch.slug))}>
                    <span class="title">
                      <span class="ch-icon" style:color={channelColor(ch.color, "inherit")}><IconGlyph icon={ch.icon} fallback="#" /></span>{ch.name}{#if q.thread_key}<span class="sep">›</span
                        >{q.label || q.thread_key}{/if}
                    </span>
                    <span class="meta">{quietText(q)}</span>
                  </a>
                  <button
                    class="link-btn"
                    onclick={() => ignore(q)}
                    title={t(q.thread_key ? "home.quiet.ignore.thread" : "home.quiet.ignore.channel")}
                    >{t("home.quiet.ignore")}</button
                  >
                </li>
              {/each}
            </ul>
          {/if}
        </section>
      </div>

      <section>
        <h2>
          {t("home.unread.title")}
          {#if unreadTotal > 0}<span class="sub">{t("home.unread.messages", { count: unreadTotal })}</span>{/if}
          {#if unread.length > 1}
            <button class="link-btn right" onclick={() => app.readAll()}>{t("sidebar.markAllRead")}</button>
          {/if}
        </h2>
        {#if unread.length === 0}
          <p class="calm">{t("home.unread.none")}</p>
        {:else}
          <div class="groups">
            {#each unread as g (g.channel_id)}
              {@const ch = chan(g.channel_id)!}
              <div class="card group">
                <div class="group-head">
                  <a href={channelPath(ch.slug)} onclick={(e) => follow(e, channelPath(ch.slug))}>
                    <span class="ch-icon" style:color={channelColor(ch.color, "inherit")}><IconGlyph icon={ch.icon} fallback="#" /></span>{ch.name}
                  </a>
                  <span class="badge {ch.unread_level ?? ''}"
                    ><span aria-hidden="true">{ch.unread}</span><span class="sr-only"
                      >{t("badge.unread", { count: ch.unread }) + levelLabel(ch.unread_level)}</span
                    ></span
                  >
                  <button class="link-btn right" onclick={() => readAll(ch)}>{t("sidebar.menu.markRead")}</button>
                </div>
                <ul class="msgs">
                  {#each g.messages as m (m.id)}
                    {@const tone = toneOf(m)}
                    <li>
                      <a class="msg" href={messagePath(m)} onclick={(e) => follow(e, messagePath(m))}>
                        <time datetime={new Date(m.created_at).toISOString()}>{when(m.created_at)}</time>
                        <span class="msg-tone {tone ?? ''}" role="img" aria-label={t(tone ? `tone.${tone}` : "tone.none")}
                          >{#if tone}<Icon name={TONE_ICON[tone]} size={16} />{:else}<span class="dot"></span>{/if}</span
                        >
                        <span class="title">{summary(m)}</span>
                        {#if m.priority === "urgent"}<span class="pill danger small">{t("common.urgent")}</span>{/if}
                      </a>
                    </li>
                  {/each}
                </ul>
                {#if ch.unread > g.messages.length}
                  <a class="more" href={channelPath(ch.slug)} onclick={(e) => follow(e, channelPath(ch.slug))}
                    >{t("home.openChannel", { count: ch.unread - g.messages.length })}<Icon name="forward" size={14} /></a
                  >
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      </section>

      {#if recent.length > 0}
        <section>
          <h2>{t("home.recent.title")}</h2>
          <ul class="card msgs recent">
            {#each recent as m (m.id)}
              {@const ch = chan(m.channel_id)!}
              {@const tone = toneOf(m)}
              <li>
                <a class="msg" href={messagePath(m)} onclick={(e) => follow(e, messagePath(m))}>
                  <time datetime={new Date(m.created_at).toISOString()}>{when(m.created_at)}</time>
                  <span class="msg-tone {tone ?? ''}" role="img" aria-label={t(tone ? `tone.${tone}` : "tone.none")}
                    >{#if tone}<Icon name={TONE_ICON[tone]} size={16} />{:else}<span class="dot"></span>{/if}</span
                  >
                  <span class="title">{summary(m)}</span>
                  {#if m.priority === "urgent"}<span class="pill danger small">{t("common.urgent")}</span>{/if}
                  <span class="recent-ch"
                    ><span class="ch-glyph" style:color={channelColor(ch.color, "inherit")}><IconGlyph icon={ch.icon} fallback="#" /></span><span class="recent-name">{ch.name}</span></span
                  >
                </a>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
    {/if}
  </div>
</div>

<style>
  .home {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  /* Header: the page's name in large type, today, and the summary. */
  header {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 14px;
    /* The channel's header height and title position (its search field makes
       it 36 px high): the borders and titles line up. */
    padding: 23px 32px 19px;
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  h1 {
    margin: 0;
    font-size: 1.75rem;
    line-height: 2.125rem;
    font-weight: 700;
    color: var(--text-strong);
  }
  /* On the title's baseline, as a channel's category. */
  h1,
  .date {
    align-self: baseline;
  }
  .date {
    color: var(--text-muted);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 0 auto;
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
  .content {
    flex: 1;
    overflow-y: auto;
    /* Centred, 1400px wide at most; the padding does it so that the
       scrollbar stays at the edge of the window. */
    padding: 24px max(32px, calc((100% - 1400px) / 2)) 40px;
    display: flex;
    flex-direction: column;
    gap: 28px;
  }
  .top {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
    gap: 28px;
    align-items: start;
  }
  section {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
  }
  h2 {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 0;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .sub {
    font-family: var(--font-sans);
    font-size: 0.8125rem;
    font-weight: 400;
    color: var(--text-muted);
  }
  .calm {
    margin: 0;
    padding: 12px 16px;
    border-radius: 12px;
    background: var(--bg-raised);
    color: var(--text-muted);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .card {
    border-radius: 12px;
    background: var(--bg-raised);
    overflow: hidden;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
  }
  .card > li + li,
  .resolved > li {
    border-top: 1px solid var(--border);
  }
  .calm-row {
    color: var(--text-muted);
  }
  .lead {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
  }
  .lead.todo {
    color: var(--accent);
  }
  .lead.danger {
    color: var(--tone-error);
  }
  .lead.warn {
    color: var(--tone-warning);
  }
  .lead.quiet {
    color: var(--info);
  }
  .lead.ok {
    color: var(--tone-success);
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    color: inherit;
  }
  .main:hover {
    text-decoration: none;
  }
  @media (hover: hover) {
    .main:hover .title {
      text-decoration: underline;
      text-underline-offset: 3px;
    }
  }
  .title {
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row .title {
    font-weight: 550;
  }
  .meta {
    color: var(--text-muted);
  }
  .tone-error {
    color: var(--tone-error);
    font-weight: 550;
  }
  .tone-warning {
    color: var(--tone-warning);
    font-weight: 550;
  }
  .sep {
    margin: 0 6px;
    color: var(--text-muted);
  }
  .ch-icon {
    margin-right: 6px;
  }
  /* Centred on the text of their line (IconGlyph's -0.15em sits a little low
     at this size). */
  .ch-icon :global(.glyph),
  .ch-glyph :global(.glyph) {
    vertical-align: -0.1em;
  }
  /* "Traité", "Marquer résolu": green outline, filled on hover. Icons
     only on a phone. */
  .act {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 36px;
    padding: 0 12px;
    border: 1px solid var(--ok);
    border-radius: 8px;
    color: var(--ok);
    font-weight: 550;
    transition:
      background-color var(--dur-fast) ease-out,
      color var(--dur-fast) ease-out;
  }
  .act:hover {
    background: var(--ok);
    color: var(--on-ok);
  }
  .link-btn {
    flex: none;
    height: 36px;
    padding: 0 10px;
    border-radius: 8px;
    color: var(--text);
    font-weight: 550;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .link-btn:hover {
    background: var(--bg-hover);
  }
  h2 .link-btn {
    height: auto;
    padding: 0;
    font-family: var(--font-sans);
    font-size: 0.8125rem;
  }
  h2 .link-btn:hover {
    background: none;
  }
  .right {
    margin-left: auto;
  }
  .resolved-toggle {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 36px;
    padding: 0 16px;
    color: var(--text-muted);
    text-align: left;
  }
  .resolved-toggle:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .check {
    display: inline-flex;
    color: var(--tone-success);
  }
  /* Open problems left to see: more than the resolved ones. Its icon is
     the rows' size, in their column. */
  .more-problems {
    gap: 12px;
    min-height: 44px;
    color: var(--text-strong);
    font-weight: 600;
  }
  .more-problems:hover {
    color: var(--text-strong);
  }
  .more-problems .check {
    width: 20px;
    justify-content: center;
  }
  .check.danger {
    color: var(--tone-error);
  }
  .check.warn {
    color: var(--tone-warning);
  }
  .chevron {
    display: inline-flex;
    transform: rotate(-90deg);
    transition: transform var(--dur-mid) ease-out;
  }
  .chevron.open {
    transform: none;
  }
  .resolved .title {
    font-weight: 400;
  }
  /* To read: a card per channel, its latest unread messages under it. */
  .groups {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 12px;
    align-items: start;
  }
  .group-head {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    padding: 4px 8px 4px 16px;
    border-bottom: 1px solid var(--border);
  }
  .group-head a {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-strong);
    font-weight: 550;
  }
  .group-head .link-btn {
    height: 28px;
    font-size: 0.75rem;
  }
  /* A group's messages share their columns (time, tone, title, urgent): the
     time column is as wide as the group's longest time, and the icons line up. */
  .msgs {
    display: grid;
    grid-template-columns: max-content 16px minmax(0, 1fr) auto;
    column-gap: 10px;
  }
  .msgs li {
    display: contents;
  }
  .msg {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: subgrid;
    align-items: center;
    min-height: 36px;
    padding: 0 16px;
    color: inherit;
  }
  .msg .pill {
    grid-column: 4;
  }
  /* The latest messages: their channel in a fifth column. */
  .msgs.recent {
    grid-template-columns: max-content 16px minmax(0, 1fr) auto minmax(0, max-content);
  }
  .recent-ch {
    grid-column: 5;
    display: flex;
    align-items: center;
    gap: 6px;
    max-width: 12rem;
    color: var(--text-muted);
    font-size: 0.8125rem;
  }
  .recent-ch .ch-glyph {
    flex: none;
  }
  .recent-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  li + li .msg {
    border-top: 1px solid var(--border);
  }
  .msg:hover {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .msg time {
    white-space: nowrap;
    color: var(--text-muted);
    font-size: 0.75rem;
  }
  .msg-tone {
    flex: none;
    display: grid;
    place-items: center;
    width: 16px;
    color: var(--text-muted);
  }
  .msg-tone.error {
    color: var(--tone-error);
  }
  .msg-tone.warning {
    color: var(--tone-warning);
  }
  .msg-tone.success {
    color: var(--tone-success);
  }
  .msg-tone.info {
    color: var(--tone-info);
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: currentColor;
  }
  .msg .title {
    flex: 1;
    min-width: 0;
  }
  .pill.small {
    font-size: 0.75rem;
    line-height: 1.25rem;
  }
  .more {
    display: flex;
    align-items: center;
    gap: 4px;
    min-height: 36px;
    padding: 0 16px;
    border-top: 1px solid var(--border);
    color: var(--text);
    font-weight: 550;
  }
  .muted {
    color: var(--text-muted);
  }
  @media (max-width: 760px) {
    /* A bar like the channel's; the summary on its own line under it. */
    header {
      gap: 2px 8px;
      padding: 8px 12px 10px 4px;
      background: var(--bg-side);
      border-bottom: 0;
    }
    .back {
      display: grid;
    }
    h1 {
      font-size: 1rem;
      line-height: 1.375rem;
    }
    h1,
    .date {
      align-self: center;
    }
    .date {
      margin-left: auto;
      font-size: 0.75rem;
    }
    .chips {
      flex-basis: 100%;
      margin: 0 0 0 8px;
    }
    .chips:empty {
      display: none;
    }
    .content {
      padding: 16px 12px 24px;
      gap: 22px;
    }
    .top {
      grid-template-columns: minmax(0, 1fr);
      gap: 22px;
    }
    .groups {
      grid-template-columns: minmax(0, 1fr);
    }
    .row {
      min-height: 44px;
      padding: 8px 8px 8px 14px;
    }
    .more-problems {
      padding-left: 14px;
    }
    .act {
      width: 44px;
      height: 44px;
      padding: 0;
      justify-content: center;
    }
    .act-label {
      display: none;
    }
    .link-btn {
      height: 44px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron,
    .act {
      transition: none;
    }
  }
</style>
