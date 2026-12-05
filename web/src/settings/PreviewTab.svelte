<script lang="ts">
  // Settings → Aperçu: paste a message as a script would send it and see
  // it as Héraut would show it. The server validates it (same code as the
  // API) and stores nothing; the draft stays in this browser.
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import Icon from "../components/Icon.svelte";
  import { kindLabel } from "../lib/settings";
  import { i18n, t, tParts } from "../lib/i18n.svelte";
  import {
    example,
    FORMATS,
    highlightJson,
    loadDraft,
    reformat,
    remoteImages,
    saveDraft,
    type Draft,
  } from "../lib/preview";
  import type { Message, PreviewResult, Token } from "../lib/types";
  import MessageItem from "../components/MessageItem.svelte";
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import Segmented from "../components/Segmented.svelte";

  let draft = $state<Draft>(loadDraft());
  let tokens = $state<Token[]>([]);
  let result = $state<PreviewResult | null>(null);
  // The server's verdict in French, in English when it has no translation.
  // The server's message is in English, with a French version.
  const errorMessage = $derived(
    result?.error ? (i18n.lang === "fr" && result.error.message_fr) || result.error.message : "",
  );
  // The last valid rendering: kept, dimmed, while the JSON is invalid.
  let shown = $state<{ message: Message; channel: string | null; resolveTone: boolean } | null>(null);
  let failed = $state<string | null>(null);
  let formatError = $state(false);
  // Vider asks once (ConfirmButton).
  let clearing = $state(false);

  // The editor is as tall as the Héraut example at least, grows with its
  // text down to the bottom of the window (the page does not scroll),
  // then scrolls inside. Resized by hand, it keeps that height.
  const EXAMPLE_ROWS = example("native").split("\n").length;
  let editor = $state<HTMLTextAreaElement>();
  let layer = $state<HTMLPreElement>();
  let manual = false;
  let pressHeight: number | null = null;

  function fit() {
    const ta = editor;
    if (!ta || manual) return;
    const box = ta.closest(".content") as HTMLElement | null;
    const bottom = box
      ? box.getBoundingClientRect().bottom - parseFloat(getComputedStyle(box).paddingBottom)
      : window.innerHeight;
    // The buttons and the verdict sit under it.
    const bar = ta.parentElement?.nextElementSibling as HTMLElement | null;
    const below = bar ? bar.offsetHeight + 8 : 0;
    const room = Math.max(160, bottom - below - ta.getBoundingClientRect().top);
    const borders = ta.offsetHeight - ta.clientHeight;
    ta.style.height = "auto"; // the rows' height, or more for a longer text
    ta.style.height = Math.min(ta.scrollHeight + borders, room) + "px";
  }

  // A drag of the resize handle: the height changed between press and release.
  function released() {
    if (pressHeight !== null && editor && editor.offsetHeight !== pressHeight) manual = true;
    pressHeight = null;
  }

  $effect(() => {
    void text;
    fit();
  });
  onMount(() => {
    window.addEventListener("resize", fit);
    window.addEventListener("pointerup", released);
    return () => {
      window.removeEventListener("resize", fit);
      window.removeEventListener("pointerup", released);
    };
  });

  const text = $derived(draft.text);
  const threadNote = $derived(tParts("preview.thread", "key"));
  const usable = $derived(tokens.filter((tk) => !tk.revoked_at && tk.kind === draft.format));
  const hidden = $derived(shown ? remoteImages(shown.message) : 0);

  onMount(() => {
    api
      .tokens()
      .then((r) => (tokens = r.tokens))
      .catch(() => (tokens = []));
  });

  // A token of the other format (or revoked) is not offered: forget it.
  $effect(() => {
    if (draft.token !== null && tokens.length > 0 && !usable.some((t) => t.id === draft.token)) draft.token = null;
  });

  $effect(() => saveDraft($state.snapshot(draft)));

  // Ask the server a little after the last keystroke; only the latest
  // answer counts.
  let seq = 0;
  $effect(() => {
    const body = text;
    const format = draft.format;
    const token = draft.token;
    const n = ++seq;
    if (body.trim() === "") {
      result = null;
      shown = null;
      failed = null;
      return;
    }
    const timer = setTimeout(async () => {
      try {
        const r = await api.preview(format, body, token);
        if (n !== seq) return;
        failed = null;
        result = r;
        if (r.message) {
          shown = { message: r.message, channel: r.channel?.name ?? null, resolveTone: !!r.resolve_tone };
        }
      } catch (e) {
        if (n === seq) failed = e instanceof Error ? e.message : String(e);
      }
    }, 300);
    return () => clearTimeout(timer);
  });

  function setText(v: string) {
    draft.text = v;
    formatError = false;
  }

  function format() {
    const v = reformat(text);
    if (v === null) formatError = true;
    else setText(v);
  }
</script>

<section>
  <p class="hint-text intro">{t("preview.hint")}</p>

  <div class="controls">
    <div class="ctl">
      <span class="flabel" id="pv-format">{t("preview.format")}</span>
      <Segmented bind:value={draft.format} labelledby="pv-format" options={FORMATS.map((f) => ({ value: f, label: kindLabel(f) }))} />
    </div>
    <label class="ctl">
      <span class="flabel">{t("preview.sentBy")}</span>
      <select
        value={draft.token === null ? "" : String(draft.token)}
        onchange={(e) => {
          const v = (e.currentTarget as HTMLSelectElement).value;
          draft.token = v === "" ? null : Number(v);
        }}
      >
        <option value="">{t("preview.noToken")}</option>
        {#each usable as tk (tk.id)}
          <option value={String(tk.id)}>{tk.name}</option>
        {/each}
      </select>
    </label>
  </div>
  {#if draft.token !== null}
    <p class="hint-text">{t("preview.token.hint")}</p>
  {:else if tokens.length > 0 && usable.length === 0}
    <p class="hint-text">{t("preview.token.none", { kind: kindLabel(draft.format) })}</p>
  {/if}

  <div class="panes">
    <div class="pane">
      <div class="pane-head">
        <span class="flabel">{t("preview.json")}</span>
      </div>
      <!-- A coloured copy of the text under a transparent textarea: the
           textarea stays the one that is typed in. -->
      <div class="editor">
        <pre class="hl mono" aria-hidden="true" bind:this={layer}>{@html highlightJson(text)}</pre>
      <textarea
        bind:this={editor}
        class="mono"
        onscroll={() => layer && editor && ((layer.scrollTop = editor.scrollTop), (layer.scrollLeft = editor.scrollLeft))}
        spellcheck="false"
        aria-label={t("preview.json")}
        placeholder={'{ "title": "…", "content": "…" }'}
        rows={EXAMPLE_ROWS}
        value={text}
        oninput={(e) => setText((e.currentTarget as HTMLTextAreaElement).value)}
        onpointerdown={() => (pressHeight = editor?.offsetHeight ?? null)}
      ></textarea>
      </div>
      <!-- The buttons, then the server's verdict. -->
      <div class="bar">
        {#if text.trim() === ""}
          <button class="btn" type="button" onclick={() => setText(example(draft.format))}>{t("token.usage.example")}</button>
        {:else}
          <button class="btn" type="button" onclick={format}>{t("preview.format.do")}</button>
          <ConfirmButton
            label={t("preview.clear")}
            small={false}
            armed={clearing}
            onarm={() => (clearing = true)}
            ondisarm={() => (clearing = false)}
            onconfirm={() => ((clearing = false), setText(""))}
          />
        {/if}
        <p class="status" aria-live="polite">
          {#if formatError}
            <span class="bad"><span class="mark"><Icon name="close" size={14} /></span>{t("preview.notJson")}</span>
          {:else if failed}
            <span class="bad"><span class="mark"><Icon name="close" size={14} /></span>{t("preview.failed", { error: failed })}</span>
          {:else if result?.error}
            <span class="bad"
              ><span class="mark"><Icon name="close" size={14} /></span>{#if result.error.field}<code>{result.error.field}</code>{" : "}{/if}{errorMessage}</span
            >
          {:else if result?.message}
            <span class="good"><span class="mark"><Icon name="check" size={14} /></span>{t("preview.valid")}</span>
          {/if}
        </p>
      </div>
    </div>

    <div class="pane">
      <div class="pane-head">
        <span class="flabel">{t("preview.render")}</span>
        {#if shown?.channel}
          {@const [before, after] = tParts("preview.in", "channel")}
          <span class="where">{before}<strong>#{shown.channel}</strong>{after}</span>
        {/if}
      </div>
      <div class="render" class:stale={!!result?.error || !!failed}>
        {#if shown}
          <div class="message">
            <MessageItem message={shown.message} readonly alone />
          </div>
          {#if result && result.ignored.length > 0}
            <p class="note">
              {t("preview.ignored")}{#each result.ignored as f, i (f)}{#if i > 0}{", "}{/if}<code>{f}</code>{/each}
            </p>
          {/if}
          {#if hidden > 0}
            <p class="note">{t("preview.images", { count: hidden })}</p>
          {/if}
          {#if shown.message.thread_key}
            <p class="note">{threadNote[0]}<code>{shown.message.thread_key}</code>{threadNote[1]}</p>
          {/if}
          {#if shown.resolveTone}
            <p class="note">{t("preview.toneAuto")}</p>
          {/if}
        {:else}
          <p class="empty">{t("preview.empty")}</p>
        {/if}
      </div>
    </div>
  </div>
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .hint-text {
    margin: 0;
  }
  .intro {
    max-width: 760px;
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 32px;
    margin-top: 8px;
  }
  .ctl {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .ctl select {
    min-width: 13rem;
  }
  .panes {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 24px;
    margin-top: 12px;
  }
  .pane {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
  }
  .pane-head {
    display: flex;
    align-items: baseline;
    gap: 12px;
    min-height: 1.5rem;
  }
  .where {
    margin-left: auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.8125rem;
    color: var(--text-muted);
  }
  .where strong {
    color: var(--text);
    font-weight: 550;
  }
  /* A code area: its own background, a little apart from the page's. */
  .editor {
    position: relative;
    display: flex;
    flex-direction: column;
    border-radius: 12px;
    background: light-dark(#eef2f7, #0a0f19);
  }
  /* The textarea and its coloured layer set their text the same way, so
     that each character sits on its copy. */
  textarea,
  .hl {
    margin: 0;
    padding: 12px 14px;
    border-width: 1px;
    border-radius: 12px;
    font-family: var(--font-mono);
    font-size: 0.875rem;
    line-height: 1.5;
    tab-size: 2;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    word-break: normal;
    scrollbar-gutter: stable;
  }
  textarea {
    position: relative;
    /* Height set by fit(); never smaller than a few lines. */
    min-height: 10rem;
    resize: vertical;
    background: transparent;
    color: transparent;
    caret-color: var(--text-strong);
  }
  textarea::selection {
    color: transparent;
    background: color-mix(in srgb, var(--accent) 30%, transparent);
  }
  .hl {
    position: absolute;
    inset: 0;
    border: 1px solid transparent;
    overflow: hidden;
    color: var(--text);
    pointer-events: none;
  }
  .hl :global(.key) {
    color: var(--info);
  }
  .hl :global(.str) {
    color: var(--ok);
  }
  .hl :global(.num),
  .hl :global(.lit) {
    color: var(--warn);
  }
  .hl :global(.punct) {
    color: var(--text-muted);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .status {
    flex: 1;
    min-width: 10rem;
    margin: 0 0 0 4px;
    font-size: 0.8125rem;
    line-height: 1.25rem;
  }
  .good {
    color: var(--ok);
  }
  .bad {
    color: var(--danger);
  }
  /* The line icon before the verdict, on the text's baseline. */
  .mark {
    display: inline-block;
    vertical-align: -2px;
    margin-right: 0.3rem;
  }
  .render {
    display: flex;
    flex-direction: column;
    gap: 8px;
    transition: opacity 150ms ease-out;
  }
  .render.stale {
    opacity: 0.45;
  }
  /* The same margin all round, a tinted card included. */
  .message {
    padding: 14px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    overflow: hidden;
  }
  /* Alone here: no gap that spaces a tinted message from its neighbours. */
  .message :global(.message) {
    margin: 0;
  }
  .note {
    margin: 0;
    font-size: 0.8125rem;
    color: var(--text-muted);
  }
  .empty {
    margin: 0;
    padding: 32px 16px;
    border: 1px dashed var(--border);
    border-radius: 12px;
    text-align: center;
    font-size: 0.875rem;
    color: var(--text-muted);
  }
  @media (max-width: 760px) {
    .panes {
      grid-template-columns: minmax(0, 1fr);
    }
    .ctl {
      width: 100%;
    }
    .ctl select {
      flex: 1;
      min-width: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .render {
      transition: none;
    }
  }
</style>
