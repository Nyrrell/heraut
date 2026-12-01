<script lang="ts">
  // The home page: what went quiet, what went wrong in the last day, and
  // what is left to read. On a computer it is what opens; on a phone the
  // summary card at the top of the channel list leads to it.
  import IconGlyph from "./IconGlyph.svelte";
  import Icon from "./Icon.svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { duration } from "../lib/format";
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
  const unreadTotal = $derived(unread.reduce((n, g) => n + (chan(g.channel_id)?.unread ?? 0), 0));
  let showResolved = $state(false);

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
  </header>

  <div class="content">
    {#if !data}
      <p class="muted">{t("common.loading")}</p>
    {:else}
      {#if todo.length > 0}
        <section>
          <h2>{t("home.todo.title")} <span class="sub">{todo.length}</span></h2>
          <ul class="card">
            {#each todo as m (m.id)}
              {@const ch = chan(m.channel_id)!}
              <li class="row">
                <span class="todo-icon" aria-hidden="true"><Icon name="bookmark" size={14} /></span>
                <a class="main" href={messagePath(m)} onclick={(e) => follow(e, messagePath(m))}>
                  <span class="title">{summary(m)}</span>
                  <span class="meta"><IconGlyph icon={ch.icon} fallback="#" /> {ch.name} · {when(m.created_at)}</span>
                </a>
                <button class="btn small ok-outline resolve" onclick={() => app.setTodo(m.id, false)} title={t("home.todo.done.title")}
                  ><Icon name="check" size={14} />{t("home.todo.done")}</button
                >
              </li>
            {/each}
          </ul>
        </section>
      {/if}
      <div class="top">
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
                  <span class="dot quiet" aria-hidden="true"></span>
                  <a class="main" href={channelPath(ch.slug)} onclick={(e) => follow(e, channelPath(ch.slug))}>
                    <span class="title">
                      <span class="ch-icon"><IconGlyph icon={ch.icon} fallback="#" /></span>{ch.name}{#if q.thread_key}<span class="sep">›</span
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

        <section>
          <h2>{t("home.problems.title")} <span class="sub">24 h</span></h2>
          {#if open.length === 0}
            <p class="calm">{t("home.problems.none")}</p>
          {:else}
            <ul class="card">
              {#each open as p (p.message.id)}
                {@const ch = chan(p.message.channel_id)!}
                {@const sev = severity(p)}
                <li class="row">
                  <span class="dot {sev.level}" aria-hidden="true"></span>
                  <a class="main" href={messagePath(p.message)} onclick={(e) => follow(e, messagePath(p.message))}>
                    <span class="title">{summary(p.message)}</span>
                    <span class="meta"><IconGlyph icon={ch.icon} fallback="#" /> {ch.name} · {when(p.message.created_at)} · {sev.label}</span>
                  </a>
                  <button class="btn small ok-outline resolve" onclick={() => resolve(p.message.id, true)} title={t("home.resolve.title")}
                    ><Icon name="check" size={14} />{t("home.resolve")}</button
                  >
                </li>
              {/each}
            </ul>
          {/if}
          {#if resolved.length > 0}
            <button class="resolved-toggle" aria-expanded={showResolved} onclick={() => (showResolved = !showResolved)}>
              <span class="check" aria-hidden="true"><Icon name="check" size={14} /></span>
              {t("home.resolved.count", { count: resolved.length })}
              <span class="chevron" class:open={showResolved}><Icon name="chevron" size={14} /></span>
            </button>
            {#if showResolved}
              <ul class="card resolved">
                {#each resolved as p (p.message.id)}
                  {@const ch = chan(p.message.channel_id)!}
                  <li class="row">
                    <span class="dot ok" aria-hidden="true"></span>
                    <a class="main" href={messagePath(p.message)} onclick={(e) => follow(e, messagePath(p.message))}>
                      <span class="title">{summary(p.message)}</span>
                      <span class="meta"
                        ><IconGlyph icon={ch.icon} fallback="#" /> {ch.name} · {when(p.message.created_at)} · {p.manual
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
                    <span class="ch-icon"><IconGlyph icon={ch.icon} fallback="#" /></span><strong>{ch.name}</strong>
                  </a>
                  <span class="badge {ch.unread_level ?? ''}" aria-label={t("badge.unread", { count: ch.unread }) + levelLabel(ch.unread_level)}
                    >{ch.unread}</span
                  >
                  <button class="link-btn right" onclick={() => readAll(ch)}>{t("sidebar.menu.markRead")}</button>
                </div>
                <ul>
                  {#each g.messages as m (m.id)}
                    <li>
                      <a class="msg" href={messagePath(m)} onclick={(e) => follow(e, messagePath(m))}>
                        <time datetime={new Date(m.created_at).toISOString()}>{when(m.created_at)}</time>
                        <span class="title">{summary(m)}</span>
                        {#if m.priority === "urgent"}<span class="pill danger">{t("common.urgent")}</span>{/if}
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
    {/if}
  </div>
</div>

<style>
  .home {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    height: 48px;
    padding: 0 1.5rem;
    border-bottom: 1px solid var(--bg-deep);
    flex: none;
  }
  h1 {
    margin: 0;
    font-size: 1rem;
    color: var(--text-strong);
  }
  .date {
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .back {
    display: none;
    place-items: center;
    width: 44px;
    height: 44px;
    color: var(--text);
  }
  .content {
    flex: 1;
    overflow-y: auto;
    /* Centred, 1400px wide at most; the padding does it so that the
       scrollbar stays at the edge of the window. */
    padding: 1.5rem max(1.5rem, calc((100% - 1400px) / 2));
    display: flex;
    flex-direction: column;
    gap: 1.75rem;
    width: 100%;
    box-sizing: border-box;
  }
  .top {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 1.5rem;
    align-items: start;
  }
  h2 {
    display: flex;
    align-items: baseline;
    gap: 0.6rem;
    margin: 0 0 0.75rem;
    font-size: 1rem;
    color: var(--text-strong);
  }
  .sub {
    font-size: 0.85rem;
    font-weight: 400;
    color: var(--text-muted);
  }
  .calm {
    margin: 0;
    padding: 0.85rem 1rem;
    border-radius: var(--radius);
    background: var(--bg-side);
    color: var(--text-muted);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .card {
    border-radius: var(--radius);
    background: var(--bg-side);
    overflow: hidden;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.65rem 1rem;
  }
  .row + .row {
    border-top: 1px solid var(--separator);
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
    }
  }
  .title {
    color: var(--text-strong);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row .title {
    font-weight: 600;
  }
  .meta {
    color: var(--text-muted);
    font-size: 0.8rem;
  }
  .sep {
    margin: 0 0.35rem;
    color: var(--text-faint);
  }
  .ch-icon {
    margin-right: 0.35rem;
  }
  .todo-icon {
    flex: none;
    display: grid;
    color: var(--accent);
  }
  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
  }
  .dot.danger {
    background: var(--tone-error);
  }
  .dot.warn {
    background: var(--tone-warning);
  }
  .dot.quiet {
    background: var(--info);
  }
  .dot.ok {
    background: var(--tone-success);
  }
  .link-btn {
    flex: none;
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .link-btn:hover {
    color: var(--text);
    text-decoration: underline;
  }
  .right {
    margin-left: auto;
  }
  .resolve {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    align-self: center;
  }
  .resolved-toggle {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.5rem;
    padding: 0.4rem 0.5rem;
    border-radius: 6px;
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .resolved-toggle:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .check {
    color: var(--tone-success);
  }
  .chevron {
    display: inline-flex;
    transform: rotate(-90deg);
    transition: transform 150ms ease-out;
  }
  .chevron.open {
    transform: none;
  }
  .resolved {
    margin-top: 0.25rem;
    opacity: 0.85;
  }
  .groups {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 1rem;
    align-items: start;
  }
  .group-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.65rem 1rem;
    border-bottom: 1px solid var(--separator);
  }
  .group-head a {
    color: var(--text-strong);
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
  .msg {
    display: flex;
    align-items: baseline;
    gap: 0.75rem;
    padding: 0.5rem 1rem;
    color: inherit;
  }
  li + li .msg {
    border-top: 1px solid var(--separator);
  }
  .msg:hover {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .msg time {
    flex: none;
    min-width: 4.5rem;
    white-space: nowrap;
    color: var(--text-faint);
    font-size: 0.75rem;
  }
  .msg .title {
    flex: 1;
    min-width: 0;
  }
  .pill {
    flex: none;
    padding: 0 0.5rem;
    border-radius: 999px;
    font-size: 0.72rem;
    font-weight: 600;
  }
  .pill.danger {
    background: color-mix(in srgb, var(--tone-error) 18%, transparent);
    color: var(--tone-error);
  }
  .more {
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 0.5rem 1rem;
    border-top: 1px solid var(--separator);
    font-size: 0.85rem;
  }
  .muted {
    color: var(--text-muted);
  }
  @media (max-width: 760px) {
    header {
      /* The back chevron and the title as in the other headers. */
      gap: 0.5rem;
      padding: 0 1rem 0 0.25rem;
    }
    .back {
      display: grid;
    }
    .date {
      margin-left: auto;
    }
    .content {
      padding: 1rem 0.75rem;
      gap: 1.25rem;
    }
    .top {
      grid-template-columns: minmax(0, 1fr);
      gap: 1.25rem;
    }
    .groups {
      grid-template-columns: minmax(0, 1fr);
    }
    .row {
      min-height: 44px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
