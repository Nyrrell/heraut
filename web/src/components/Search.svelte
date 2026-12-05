<script lang="ts">
  // The search panel: every channel or the open one, with filters (tone,
  // priority, sender, period). A result opens the message in its channel.
  import IconGlyph from "./IconGlyph.svelte";
  import { onMount, tick } from "svelte";
  import { app } from "../lib/app.svelte";
  import { api, Unauthorized } from "../lib/api";
  import { channelById } from "../lib/model";
  import { messageURL } from "../lib/notify";
  import { threadPath } from "../lib/router";
  import { channelColor, fullDate, shortDate } from "../lib/format";
  import {
    stripMarkdown,
    PERIODS,
    PRIORITY_FILTERS,
    TONE_FILTERS,
    emptyForm,
    filterCount,
    snippetParts,
    toParams,
    type SearchForm,
  } from "../lib/search";
  import type { Message, SearchHit } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import Icon from "./Icon.svelte";
  import FilterMenu from "./FilterMenu.svelte";
  import EmptyState from "./EmptyState.svelte";
  import MessageItem from "./MessageItem.svelte";
  import { PHONE } from "../lib/swipe";
  import { sortByPosition } from "../lib/settings";

  const here = app.current;
  let form = $state<SearchForm>({
    ...emptyForm(),
    text: app.searchStart.text,
    channel: app.searchStart.here && here ? here.id : null,
  });
  let results = $state<SearchHit[]>([]);
  let more = $state(false);
  let loading = $state(false);
  let error = $state("");
  let searched = $state(false); // a search ran for the current form
  let senders = $state<string[]>([]);
  let input: HTMLInputElement | undefined = $state();

  let generation = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function run(next = false): Promise<void> {
    const params = toParams(form);
    const mine = ++generation;
    if (!params) {
      results = [];
      more = false;
      searched = false;
      error = "";
      return;
    }
    if (next) params.before = results.at(-1)?.message.id;
    loading = true;
    try {
      const res = await api.search(params);
      if (mine !== generation) return; // the form changed since
      results = next ? [...results, ...res.results] : res.results;
      more = res.more;
      searched = true;
      error = "";
    } catch (e) {
      if (mine !== generation) return;
      error = e instanceof Unauthorized ? t("common.sessionExpired") : app.failed(e);
    } finally {
      if (mine === generation) loading = false;
    }
  }

  // Search as one types, a moment after the last key.
  $effect(() => {
    void JSON.stringify(form);
    clearTimeout(timer);
    timer = setTimeout(() => void run(), 250);
    return () => clearTimeout(timer);
  });

  onMount(() => {
    void tick().then(() => input?.focus());
    api.senders().then(
      (r) => (senders = r.senders),
      () => {},
    );
  });

  function close(): void {
    app.searchOpen = false;
  }

  function open(m: Message): void {
    const ch = channelById(app.state, m.channel_id);
    if (!ch) return;
    close();
    // An earlier message of a thread is folded in its channel: open the thread on it.
    app.navigate(m.superseded_by !== undefined ? threadPath(ch.slug, m.id) : messageURL(ch.slug, m.id));
  }

  function toggle<T>(list: T[], v: T): T[] {
    return list.includes(v) ? list.filter((x) => x !== v) : [...list, v];
  }

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    }
  }

  // The line under a result: what matched, unless it is only the title or
  // the sender shown above it; else the start of the text.
  function excerpt(h: SearchHit): string {
    const m = h.message;
    if (h.snippet) {
      const plain = plainText(h.snippet.replace(/[\x02\x03]/g, ""));
      if (plain !== plainText(titleOf(m)) && plain !== plainText(m.author_name ?? "")) return stripMarkdown(h.snippet);
    }
    const e = m.embeds?.[0];
    return stripMarkdown(m.content || e?.description || "").slice(0, 160);
  }

  const plainText = (s: string) => s.replace(/\s+/g, " ").trim().toLowerCase();

  function titleOf(m: Message): string {
    return m.title || m.embeds?.[0]?.title || m.author_name || t("search.untitled");
  }

  const filters = $derived(filterCount(form));

  // On a computer, the chosen result shows on the right; arrows move the
  // choice, Entrée opens it. On a phone, a result opens at once.
  let phone = $state(matchMedia(PHONE).matches);
  $effect(() => {
    const mq = matchMedia(PHONE);
    const on = () => (phone = mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  });
  // The right side shows every result, as in a channel. Its scrolling
  // chooses the result on the left; a result chosen on the left (click,
  // arrows) scrolls the right side to it.
  let selected = $state(0);
  $effect(() => {
    void results;
    if (selected >= results.length) selected = 0;
  });
  const current = $derived(phone ? null : (results[selected]?.message ?? null));
  let list: HTMLUListElement | undefined = $state();
  let feed: HTMLDivElement | undefined = $state();
  // While the right side scrolls to a chosen result, its scrolling does not
  // choose.
  let steering = false;
  let steerTimer: ReturnType<typeof setTimeout> | undefined;

  function showLeft(i: number): void {
    list?.children[i]?.scrollIntoView({ block: "nearest" });
  }
  function choose(i: number): void {
    selected = i;
    showLeft(i);
    const el = feed?.querySelector<HTMLElement>(`[data-i="${i}"]`);
    if (!feed || !el) return;
    steering = true;
    clearTimeout(steerTimer);
    const smooth = !matchMedia("(prefers-reduced-motion: reduce)").matches;
    feed.scrollTo({ top: el.offsetTop - feed.offsetTop - 8, behavior: smooth ? "smooth" : "auto" });
    steerTimer = setTimeout(() => (steering = false), smooth ? 600 : 50);
  }
  // The result under a line that goes down the right side as it scrolls:
  // at the top, the first one; at the bottom, the last one.
  function onFeedScroll(): void {
    if (!feed || steering) return;
    const max = Math.max(1, feed.scrollHeight - feed.clientHeight);
    const line = feed.scrollTop + feed.clientHeight * Math.min(1, feed.scrollTop / max);
    const items = feed.querySelectorAll<HTMLElement>("[data-i]");
    let at = 0;
    for (const el of items) {
      if (el.offsetTop - feed.offsetTop <= line) at = Number(el.dataset.i);
      else break;
    }
    if (at !== selected) {
      selected = at;
      showLeft(at);
    }
  }
  // Arrows and Entrée anywhere in the search, but in another field (a
  // filter's search, the dates).
  function onPanelKey(e: KeyboardEvent): void {
    if (phone || results.length === 0) return;
    const el = e.target as HTMLElement;
    if (el !== input && (el.tagName === "INPUT" || el.tagName === "SELECT" || el.tagName === "TEXTAREA")) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      choose(Math.max(0, Math.min(results.length - 1, selected + (e.key === "ArrowDown" ? 1 : -1))));
    } else if (e.key === "Enter" && current && (el === input || el.tagName !== "BUTTON")) {
      e.preventDefault();
      open(current);
    }
  }
  function pick(i: number, m: Message): void {
    if (phone) open(m);
    else choose(i);
  }

  // What each filter button shows: its first value, and how many more.
  function summary(labels: string[]): string {
    return labels.length === 0 ? "" : labels.length === 1 ? labels[0] : `${labels[0]} +${labels.length - 1}`;
  }
  const toneValue = $derived(summary(TONE_FILTERS.filter((f) => form.tones.includes(f.value)).map((f) => t(f.label))));
  const priorityValue = $derived(summary(PRIORITY_FILTERS.filter((p) => form.priorities.includes(p.value)).map((p) => t(p.label))));
  const periodValue = $derived(form.period === "any" ? "" : t(PERIODS.find((p) => p.value === form.period)!.label));
  // Any channel, the open one first.
  let channelFind = $state("");
  const channelList = $derived.by(() => {
    const all = sortByPosition(app.state.channels);
    const ordered = here ? [...all.filter((c) => c.id === here.id), ...all.filter((c) => c.id !== here.id)] : all;
    const q = channelFind.trim().toLowerCase();
    return q ? ordered.filter((c) => c.name.toLowerCase().includes(q)) : ordered;
  });
  const channelValue = $derived(form.channel === null ? t("search.allChannels") : (channelById(app.state, form.channel)?.name ?? ""));
  let senderFind = $state("");
  const senderList = $derived(senders.filter((s) => s.toLowerCase().includes(senderFind.trim().toLowerCase())));

  const TONE_ICON = { error: "toneError", warning: "toneWarning", success: "toneSuccess", info: "toneInfo" } as const;
</script>

<svelte:window onkeydown={onKey} />

{#snippet toneMark(m: Message)}
  <span class="mark" data-tone={m.tone} role="img" aria-label={m.tone ? t(`tone.${m.tone}`) : t("tone.none")}>
    {#if m.tone}<Icon name={TONE_ICON[m.tone]} size={18} />{:else}<span class="dot"></span>{/if}
  </span>
{/snippet}

<div class="backdrop" onclick={close} role="presentation"></div>
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="panel" role="dialog" aria-modal="true" aria-label={t("sidebar.search")} tabindex="-1" onkeydown={onPanelKey}>
  <div class="bar">
    {#if phone}
      <button class="close" onclick={close} aria-label={t("common.close")}><Icon name="back" size={22} /></button>
    {:else}
      <Icon name="search" />
    {/if}
    <input
      bind:this={input}
      bind:value={form.text}
      type="search"
      placeholder={t("search.placeholder")}
      aria-label={t("search.words")}
      enterkeyhint="search"
    />
    {#if !phone}
      <kbd>{t("search.esc")}</kbd>
      <button class="close" onclick={close} aria-label={t("common.close")}><Icon name="close" /></button>
    {/if}
  </div>

  <div class="options">
    <div class="filters">
      <FilterMenu label={t("search.channel")} value={channelValue}>
        <input class="find" type="search" bind:value={channelFind} placeholder={t("search.channel.find")} aria-label={t("search.channel.find")} />
        <label class="opt">
          <input type="radio" name="search-channel" checked={form.channel === null} onchange={() => (form.channel = null)} />
          {t("search.allChannels")}
        </label>
        {#each channelList as c (c.id)}
          <label class="opt">
            <input type="radio" name="search-channel" checked={form.channel === c.id} onchange={() => (form.channel = c.id)} />
            <span class="opt-mark" style:color={channelColor(c.color)}><IconGlyph icon={c.icon} fallback="#" /></span>
            <span class="opt-text">{c.name}</span>
          </label>
        {/each}
      </FilterMenu>
      <FilterMenu label={t("search.tone")} value={toneValue}>
        {#each TONE_FILTERS as f (f.value)}
          <label class="opt">
            <input type="checkbox" checked={form.tones.includes(f.value)} onchange={() => (form.tones = toggle(form.tones, f.value))} />
            <span class="opt-mark" data-tone={f.value}>
              {#if f.value !== "none"}<Icon name={TONE_ICON[f.value]} size={16} />{:else}<span class="dot"></span>{/if}
            </span>
            {t(f.label)}
          </label>
        {/each}
      </FilterMenu>
      <FilterMenu label={t("search.priority")} value={priorityValue}>
        {#each PRIORITY_FILTERS as p (p.value)}
          <label class="opt">
            <input type="checkbox" checked={form.priorities.includes(p.value)} onchange={() => (form.priorities = toggle(form.priorities, p.value))} />
            {t(p.label)}
          </label>
        {/each}
      </FilterMenu>
      <FilterMenu label={t("search.sender")} value={form.sender}>
        <input class="find" type="search" bind:value={senderFind} placeholder={t("search.sender.find")} aria-label={t("search.sender.find")} />
        <label class="opt">
          <input type="radio" name="search-sender" checked={form.sender === ""} onchange={() => (form.sender = "")} />
          {t("search.sender.all")}
        </label>
        {#each senderList as v (v)}
          <label class="opt">
            <input type="radio" name="search-sender" checked={form.sender === v} onchange={() => (form.sender = v)} />
            <span class="opt-text">{v}</span>
          </label>
        {/each}
      </FilterMenu>
      <FilterMenu label={t("search.period")} value={periodValue}>
        {#each PERIODS as p (p.value)}
          <label class="opt">
            <input type="radio" name="search-period" checked={form.period === p.value} onchange={() => (form.period = p.value)} />
            {t(p.label)}
          </label>
        {/each}
        {#if form.period === "custom"}
          <div class="dates">
            <label><span>{t("search.from")}</span><input type="date" bind:value={form.from} /></label>
            <label><span>{t("search.to")}</span><input type="date" bind:value={form.to} /></label>
          </div>
        {/if}
      </FilterMenu>
      {#if filters > 0 && !phone}
        <button class="clear" onclick={() => (form = { ...emptyForm(), text: form.text, channel: form.channel })}>
          {t("search.clearFilters")}
        </button>
      {/if}
    </div>
  </div>

  <div class="main">
    <div class="results" aria-live="polite">
      {#if error}
        <p class="hint form-error">{error}</p>
      {:else if !toParams(form)}
        <p class="hint">{t("search.help")}</p>
      {:else if searched && results.length === 0 && !loading}
        <EmptyState title={t("search.none")}>
          {#snippet icon()}<Icon name="search" size={20} />{/snippet}
          {#snippet hint()}{t("search.none.hint")}{/snippet}
        </EmptyState>
      {:else if searched}
        <div class="count">
          <span>{t("search.count", { count: results.length, more: more ? "+" : "" })}</span>
          {#if filters > 0 && phone}
            <button class="clear" onclick={() => (form = { ...emptyForm(), text: form.text, channel: form.channel })}>{t("search.clearFilters")}</button>
          {/if}
        </div>
      {/if}
      <ul bind:this={list}>
        {#each results as h, i (h.message.id)}
          {@const m = h.message}
          {@const ch = channelById(app.state, m.channel_id)}
          <li>
            <button class="hit" aria-current={!phone && i === selected ? "true" : undefined} onclick={() => pick(i, m)} ondblclick={() => open(m)}>
              {@render toneMark(m)}
              <span class="hit-body">
                <span class="line1">
                  <span class="title">{titleOf(m)}</span>
                  {#if m.priority === "urgent"}<span class="badge urgent">{t("severity.urgent")}</span>{/if}
                  <time title={fullDate(m.created_at)}>{shortDate(m.created_at)}</time>
                </span>
                <span class="meta">
                  {#if ch}<span class="ch" style:color={channelColor(ch.color)}><IconGlyph icon={ch.icon} fallback="#" /></span>{ch.name}{/if}{#if m.author_name}{" · "}{m.author_name}{/if}
                </span>
                {#if excerpt(h)}
                  <span class="snippet">
                    {#each snippetParts(excerpt(h)) as part, j (j)}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}
                  </span>
                {/if}
              </span>
            </button>
          </li>
        {/each}
      </ul>
      {#if loading}
        <p class="hint">{t("search.searching")}</p>
      {:else if more}
        <button class="btn small more" onclick={() => void run(true)}>{t("search.more")}</button>
      {/if}
    </div>

    {#if !phone}
      <div class="feed" bind:this={feed} onscroll={onFeedScroll} role="region" aria-label={t("search.preview")}>
        {#each results as h, i (h.message.id)}
          {@const m = h.message}
          {@const ch = channelById(app.state, m.channel_id)}
          <article data-i={i} class:on={i === selected}>
            <header>
              {#if ch}<span class="ch" style:color={channelColor(ch.color)}><IconGlyph icon={ch.icon} fallback="#" /></span><span class="ch-name">{ch.name}</span>{/if}
              <span class="sep">·</span><time>{fullDate(m.created_at)}</time>
              <button
                class="go"
                onclick={() => open(m)}
                aria-label={t("search.open")}
                title={i === selected ? `${t("search.open")} (${t("search.enter")})` : t("search.open")}><Icon name="forward" size={16} /></button
              >
            </header>
            <MessageItem message={m} readonly alone />
          </article>
        {:else}
          <p class="hint pv-empty">{t("search.preview.empty")}</p>
        {/each}
      </div>
    {/if}
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 0.5);
    z-index: 40;
  }
  .panel {
    position: fixed;
    z-index: 41;
    top: 6vh;
    left: 50%;
    transform: translateX(-50%);
    width: min(1100px, calc(100% - 48px));
    height: min(760px, 88vh);
    display: flex;
    flex-direction: column;
    background: var(--bg-over);
    border: 1px solid var(--border-over);
    border-radius: 14px;
    box-shadow: var(--shadow-over);
    overflow: hidden;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 56px;
    padding: 0 12px 0 18px;
    border-bottom: 1px solid var(--border);
    color: var(--text-muted);
    flex: none;
  }
  /* One close button: not the browser's clear button too. */
  .bar input::-webkit-search-cancel-button {
    appearance: none;
  }
  .bar input {
    flex: 1;
    min-width: 0;
    height: auto;
    border: none;
    background: none;
    box-shadow: none;
    padding: 0;
    font-size: 1.0625rem;
    color: var(--text-strong);
    outline: none;
  }
  kbd {
    padding: 1px 6px;
    border: 1px solid var(--border);
    border-radius: 5px;
    font: inherit;
    font-size: 0.6875rem;
    color: var(--text-muted);
  }
  .close {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 8px;
    color: var(--text-muted);
  }
  .close:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .options {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    padding: 10px 18px;
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  .filters {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .clear {
    flex: none;
    padding: 0 6px;
    font-size: 0.8125rem;
    color: var(--text-muted);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
  .clear:hover {
    color: var(--text);
  }
  /* The options of a filter's panel. */
  .opt {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 34px;
    padding: 0 8px;
    border-radius: 6px;
    font-size: 0.875rem;
    color: var(--text);
    cursor: pointer;
  }
  .opt:hover {
    background: var(--bg-hover);
  }
  .opt input {
    margin: 0;
    accent-color: var(--accent);
  }
  .opt-mark {
    display: grid;
    place-items: center;
    width: 16px;
  }
  .opt-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 18rem;
  }
  .find {
    width: 100%;
    height: 32px;
    margin-bottom: 4px;
  }
  .dates {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 6px 8px 4px;
    border-top: 1px solid var(--border);
    margin-top: 4px;
  }
  .dates label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    font-size: 0.8125rem;
    color: var(--text-muted);
  }
  .dates input {
    height: 32px;
  }
  .main {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(0, 420px) minmax(0, 1fr);
  }
  .main {
    /* Separators: --border is too close to these backgrounds in the dark
       theme. */
    --sep: light-dark(var(--border), color-mix(in srgb, var(--text) 16%, transparent));
  }
  .results {
    overflow-y: auto;
    padding: 6px 8px 12px;
    border-right: 1px solid var(--border);
  }
  .count {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 6px 10px 6px;
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--text-muted);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  /* A separator over each result but the first; it fades on either side
     of the chosen or hovered one, whose background is enough. */
  li + li {
    border-top: 1px solid var(--sep);
  }
  li:has(.hit[aria-current="true"], .hit:hover),
  li:has(.hit[aria-current="true"], .hit:hover) + li {
    border-top-color: transparent;
  }
  .hit {
    display: flex;
    gap: 10px;
    width: 100%;
    text-align: left;
    padding: 10px;
    border-radius: 10px;
  }
  .hit:hover {
    background: var(--bg-hover);
  }
  .hit[aria-current="true"] {
    background: var(--bg-active);
  }
  .mark {
    flex: none;
    display: grid;
    place-items: center;
    width: 18px;
    height: 20px;
    color: var(--text-muted);
  }
  .mark[data-tone="error"],
  .opt-mark[data-tone="error"] {
    color: var(--tone-error);
  }
  .mark[data-tone="warning"],
  .opt-mark[data-tone="warning"] {
    color: var(--tone-warning);
  }
  .mark[data-tone="success"],
  .opt-mark[data-tone="success"] {
    color: var(--tone-success);
  }
  .mark[data-tone="info"],
  .opt-mark[data-tone="info"] {
    color: var(--tone-info);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--text-muted);
  }
  .hit-body {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .line1 {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--text-strong);
  }
  .line1 time {
    flex: none;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 5px;
    min-width: 0;
    font-size: 0.75rem;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
  }
  .ch {
    display: inline-grid;
    place-items: center;
    font-size: 0.875rem;
  }
  .snippet {
    font-size: 0.8125rem;
    color: var(--text);
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    white-space: pre-line;
  }
  mark {
    background: color-mix(in srgb, var(--warn) 35%, transparent);
    color: var(--text-strong);
    border-radius: 3px;
    padding: 0 1px;
  }
  .hint {
    margin: 0;
    padding: 12px 10px;
    color: var(--text-muted);
    font-size: 0.875rem;
  }
  .more {
    margin: 8px 10px;
  }
  .feed {
    overflow-y: auto;
    padding: 8px 12px 20px;
    background: var(--bg);
    display: flex;
    flex-direction: column;
  }
  /* Each result as in its channel, under a line that says where and when. */
  article {
    padding: 14px 14px 16px;
    border-radius: 12px;
  }
  article + article {
    border-top: 1px solid var(--sep);
  }
  /* The result chosen on the left: a lighter background, a border, and
     no separator around it. */
  article.on {
    background: var(--bg-hover);
    box-shadow: inset 0 0 0 1px var(--sep);
  }
  article.on,
  article.on + article {
    border-top-color: transparent;
  }
  article header {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    margin-bottom: 8px;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .ch-name {
    color: var(--text);
    font-weight: 550;
  }
  /* The result chosen on the left: its line stands out. */
  article.on .ch-name {
    color: var(--text-strong);
  }
  article :global(.message) {
    margin: 0;
  }
  /* Open it: a small button, always there. */
  .go {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    margin-left: auto;
    border: 1px solid var(--border);
    border-radius: 7px;
    color: var(--text-muted);
  }
  .go:hover {
    background: var(--bg-hover);
    color: var(--text-strong);
  }
  .pv-empty {
    margin: auto;
    text-align: center;
  }
  /* Phones: the whole screen, under the system bars (the app pads them);
     no preview, the filters on one line that scrolls. */
  @media (max-width: 760px) {
    .panel {
      top: 0;
      left: 0;
      transform: none;
      width: 100%;
      height: 100%;
      border-radius: 0;
      border: none;
      background: var(--bg);
    }
    .bar {
      gap: 4px;
      height: 60px;
      padding: 0 12px 0 4px;
      background: var(--bg-side);
    }
    .close {
      width: 44px;
      height: 44px;
      color: var(--text);
    }
    .options {
      flex-direction: column;
      align-items: stretch;
      padding: 10px 0;
    }
    .filters {
      overflow-x: auto;
      padding: 0 12px;
      scrollbar-width: none;
    }
    .main {
      grid-template-columns: minmax(0, 1fr);
    }
    .results {
      border-right: none;
      padding: 4px 4px 24px;
    }
  }
</style>
