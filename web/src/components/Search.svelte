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
  import { cssColor, fullDate, shortDate } from "../lib/format";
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

  const here = app.current;
  let form = $state<SearchForm>({
    ...emptyForm(),
    text: app.searchStart.text,
    channel: app.searchStart.here && here ? here.id : null,
  });
  let showFilters = $state(false);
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
</script>

<svelte:window onkeydown={onKey} />

<div class="backdrop" onclick={close} role="presentation"></div>
<div class="panel" role="dialog" aria-modal="true" aria-label={t("sidebar.search")}>
  <div class="bar">
    <Icon name="search" />
    <input
      bind:this={input}
      bind:value={form.text}
      type="search"
      placeholder={t("search.placeholder")}
      aria-label={t("search.words")}
      enterkeyhint="search"
    />
    <button class="close" onclick={close} aria-label={t("common.close")}><Icon name="close" /></button>
  </div>

  <div class="options">
    {#if here}
      <div class="scope" role="radiogroup" aria-label={t("search.where")}>
        <button role="radio" aria-checked={form.channel === null} class:on={form.channel === null} onclick={() => (form.channel = null)}>
          {t("search.allChannels")}
        </button>
        <button role="radio" aria-checked={form.channel === here.id} class:on={form.channel === here.id} onclick={() => (form.channel = here.id)}>
          <IconGlyph icon={here.icon} fallback="#" /> {here.name}
        </button>
      </div>
    {/if}
    <button class="filters-toggle" class:on={filters > 0} aria-expanded={showFilters} onclick={() => (showFilters = !showFilters)}>
      {t("search.filters")}{filters > 0 ? ` (${filters})` : ""}
      <span class="chevron" class:open={showFilters}><Icon name="chevron" size={14} /></span>
    </button>
  </div>

  {#if showFilters}
    <div class="filters">
      <div class="row" role="group" aria-label={t("search.tone")}>
        <span class="label">{t("search.tone")}</span>
        {#each TONE_FILTERS as f (f.value)}
          <button class="chip tone-{f.value}" class:on={form.tones.includes(f.value)} aria-pressed={form.tones.includes(f.value)}
            onclick={() => (form.tones = toggle(form.tones, f.value))}>{t(f.label)}</button>
        {/each}
      </div>
      <div class="row" role="group" aria-label={t("search.priority")}>
        <span class="label">{t("search.priority")}</span>
        {#each PRIORITY_FILTERS as p (p.value)}
          <button class="chip" class:on={form.priorities.includes(p.value)} aria-pressed={form.priorities.includes(p.value)}
            onclick={() => (form.priorities = toggle(form.priorities, p.value))}>{t(p.label)}</button>
        {/each}
      </div>
      <label class="row">
        <span class="label">{t("search.sender")}</span>
        <input type="text" bind:value={form.sender} list="search-senders" placeholder={t("search.sender.all")} />
        <datalist id="search-senders">
          {#each senders as s (s)}<option value={s}></option>{/each}
        </datalist>
      </label>
      <div class="row">
        <span class="label">{t("search.period")}</span>
        <select bind:value={form.period} aria-label={t("search.period")}>
          {#each PERIODS as p (p.value)}<option value={p.value}>{t(p.label)}</option>{/each}
        </select>
        {#if form.period === "custom"}
          <input type="date" bind:value={form.from} aria-label={t("search.from")} />
          <span class="muted">{t("search.to.word")}</span>
          <input type="date" bind:value={form.to} aria-label={t("search.to")} />
        {/if}
      </div>
      {#if filters > 0}
        <button class="btn ghost small" onclick={() => (form = { ...emptyForm(), text: form.text, channel: form.channel })}>
          {t("search.clearFilters")}
        </button>
      {/if}
    </div>
  {/if}

  <div class="results" aria-live="polite">
    {#if error}
      <p class="hint form-error">{error}</p>
    {:else if !toParams(form)}
      <p class="hint">{t("search.help")}</p>
    {:else if searched && results.length === 0 && !loading}
      <p class="hint">{t("search.none")}</p>
    {/if}
    <ul>
      {#each results as h (h.message.id)}
        {@const m = h.message}
        {@const ch = channelById(app.state, m.channel_id)}
        <li>
          <button class="hit" class:tone={!!m.tone} data-tone={m.tone} onclick={() => open(m)}>
            <span class="meta">
              {#if ch}<span class="ch" style:color={cssColor(ch.color, "var(--text-faint)")}><IconGlyph icon={ch.icon} fallback="#" /></span> {ch.name}{/if}
              {#if m.author_name}· {m.author_name}{/if}
              · <time title={fullDate(m.created_at)}>{shortDate(m.created_at)}</time>
              {#if m.priority === "urgent"}<span class="tag bad">{t("severity.urgent")}</span>{/if}
            </span>
            <span class="title">{titleOf(m)}</span>
            {#if excerpt(h)}
              <span class="snippet">
                {#each snippetParts(excerpt(h)) as part, i (i)}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}
              </span>
            {/if}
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
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 0.45);
    z-index: 40;
  }
  .panel {
    position: fixed;
    z-index: 41;
    top: 8vh;
    left: 50%;
    transform: translateX(-50%);
    width: min(680px, calc(100% - 32px));
    max-height: 84vh;
    display: flex;
    flex-direction: column;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: 0 12px 40px rgb(0 0 0 / 0.4);
    overflow: hidden;
  }
  /* Phones: the whole screen, under the system bars (the app pads them). */
  @media (max-width: 700px) {
    .panel {
      top: 0;
      left: 0;
      transform: none;
      width: 100%;
      height: 100%;
      max-height: none;
      border-radius: 0;
      border: none;
    }
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.6rem 0.9rem;
    border-bottom: 1px solid var(--border);
    color: var(--text-muted);
  }
  /* One close button: not the browser's clear button too. */
  .bar input::-webkit-search-cancel-button {
    appearance: none;
  }
  .bar input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    font-size: 1rem;
    color: var(--text);
    padding: 0.3rem 0;
    outline: none;
  }
  .close {
    padding: 0.25rem 0.4rem;
    border-radius: 4px;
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
    gap: 0.5rem;
    padding: 0.5rem 0.9rem;
    border-bottom: 1px solid var(--border);
  }
  .scope {
    display: flex;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
  }
  .scope button {
    padding: 0.25rem 0.6rem;
    font-size: 0.85rem;
    color: var(--text-muted);
  }
  .scope button.on {
    background: var(--bg-active);
    color: var(--text-strong);
  }
  .filters-toggle {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    margin-left: auto;
    font-size: 0.85rem;
    color: var(--text-muted);
    padding: 0.25rem 0.5rem;
    border-radius: 6px;
  }
  .chevron {
    display: inline-flex;
    transition: transform 150ms ease-out;
  }
  .chevron.open {
    transform: rotate(180deg);
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
  .filters-toggle.on {
    color: var(--accent);
  }
  .filters {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.6rem 0.9rem;
    border-bottom: 1px solid var(--border);
    background: var(--bg-side);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }
  .label {
    width: 6.5rem;
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .chip {
    padding: 0.15rem 0.55rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .chip.on {
    border-color: var(--accent);
    background: var(--bg-active);
    color: var(--text-strong);
  }
  .chip.tone-error.on {
    border-color: var(--tone-error);
  }
  .chip.tone-warning.on {
    border-color: var(--tone-warning);
  }
  .chip.tone-success.on {
    border-color: var(--tone-success);
  }
  .chip.tone-info.on {
    border-color: var(--tone-info);
  }
  .row input[type="text"],
  .row select {
    flex: 1;
    min-width: 10rem;
  }
  .results {
    overflow-y: auto;
    padding: 0.25rem 0 0.75rem;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .hit {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    width: 100%;
    text-align: left;
    padding: 0.55rem 0.9rem;
    border-left: 3px solid transparent;
  }
  .hit:hover,
  .hit:focus-visible {
    background: var(--bg-hover);
  }
  .hit[data-tone="error"] {
    border-left-color: var(--tone-error);
  }
  .hit[data-tone="warning"] {
    border-left-color: var(--tone-warning);
  }
  .hit[data-tone="success"] {
    border-left-color: var(--tone-success);
  }
  .hit[data-tone="info"] {
    border-left-color: var(--tone-info);
  }
  .meta {
    font-size: 0.78rem;
    color: var(--text-muted);
  }
  .ch {
    font-weight: 700;
  }
  .title {
    font-weight: 600;
    color: var(--text-strong);
  }
  .snippet {
    font-size: 0.88rem;
    color: var(--text);
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    white-space: pre-line;
  }
  mark {
    background: color-mix(in srgb, var(--warn) 45%, transparent);
    color: inherit;
    border-radius: 2px;
  }
  .hint {
    padding: 0.75rem 0.9rem;
    color: var(--text-muted);
    font-size: 0.9rem;
  }
  .more {
    margin: 0.5rem 0.9rem;
  }
</style>
