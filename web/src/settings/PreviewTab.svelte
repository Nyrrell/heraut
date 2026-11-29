<script lang="ts">
  // Settings → Aperçu: paste a message as a script would send it and see
  // it as Héraut would show it. The server validates it (same code as the
  // API) and stores nothing; the draft stays in this browser.
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { KIND_LABELS } from "../lib/settings";
  import {
    EXAMPLES,
    FORMAT_LABELS,
    loadDraft,
    reformat,
    remoteImages,
    saveDraft,
    type Draft,
  } from "../lib/preview";
  import type { Message, PreviewResult, Token } from "../lib/types";
  import MessageItem from "../components/MessageItem.svelte";

  let draft = $state<Draft>(loadDraft());
  let tokens = $state<Token[]>([]);
  let result = $state<PreviewResult | null>(null);
  // The last valid rendering: kept, dimmed, while the JSON is invalid.
  let shown = $state<{ message: Message; channel: string | null; resolveTone: boolean } | null>(null);
  let failed = $state<string | null>(null);
  let formatError = $state(false);
  // Vider asks once: the button says Confirmer until clicked again.
  let clearing = $state(false);

  // The editor is as tall as the Héraut example at least, grows with its
  // text down to the bottom of the window (the page does not scroll),
  // then scrolls inside. Resized by hand, it keeps that height.
  const EXAMPLE_ROWS = EXAMPLES.native.split("\n").length;
  let editor = $state<HTMLTextAreaElement>();
  let manual = false;
  let pressHeight: number | null = null;

  function fit() {
    const ta = editor;
    if (!ta || manual) return;
    const box = ta.closest(".content") as HTMLElement | null;
    const bottom = box
      ? box.getBoundingClientRect().bottom - parseFloat(getComputedStyle(box).paddingBottom)
      : window.innerHeight;
    const room = Math.max(160, bottom - ta.getBoundingClientRect().top);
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

  // The status line as plain text, for its tooltip.
  const statusText = $derived.by(() => {
    let s = "";
    if (formatError) s = "Ce n'est pas du JSON valide : impossible de le formater.";
    else if (failed) s = "Le serveur n'a pas pu vérifier le message : " + failed;
    else if (result?.error) s = (result.error.field ? result.error.field + " : " : "") + result.error.message;
    else if (result?.message) s = "Message valide";
    return s;
  });
  // The line above the rendering, for its tooltip.
  const whereText = $derived(
    [
      shown?.channel ? "Dans #" + shown.channel : "",
      result && result.ignored.length > 0 ? "Champs ignorés par Héraut : " + result.ignored.join(", ") : "",
    ]
      .filter(Boolean)
      .join(" · "),
  );

  const text = $derived(draft.text);
  const usable = $derived(tokens.filter((t) => !t.revoked_at && t.kind === draft.format));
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

<!-- wide: wider than the other settings tabs (see Settings.svelte) -->
<section class="wide">
  <h2>Aperçu d'un message</h2>
  <p class="hint-text">
    Colle un message tel qu'un script l'envoie pour voir comment Héraut l'affichera. Il est vérifié par le serveur
    comme à l'envoi, mais rien n'est enregistré ni notifié.
  </p>

  <div class="controls">
    <label class="field">
      <span>Format</span>
      <select bind:value={draft.format}>
        {#each Object.entries(FORMAT_LABELS) as [f, label] (f)}
          <option value={f}>{label}</option>
        {/each}
      </select>
    </label>
    <label class="field">
      <span>Envoyé par</span>
      <select
        value={draft.token === null ? "" : String(draft.token)}
        onchange={(e) => {
          const v = (e.currentTarget as HTMLSelectElement).value;
          draft.token = v === "" ? null : Number(v);
        }}
      >
        <option value="">Aucun token</option>
        {#each usable as t (t.id)}
          <option value={String(t.id)}>{t.name}</option>
        {/each}
      </select>
    </label>
  </div>
  {#if draft.token !== null}
    <p class="hint-text">
      Les valeurs par défaut et le salon de ce token s'appliquent comme à l'envoi ; il n'envoie rien.
    </p>
  {:else if tokens.length > 0 && usable.length === 0}
    <p class="hint-text">Aucun token {KIND_LABELS[draft.format]} actif pour appliquer ses valeurs par défaut.</p>
  {/if}

  <div class="panes">
    <div class="pane">
      <div class="pane-head">
        <span class="label">JSON</span>
      </div>
      <!-- One reserved line, above the editor: it never pushes it down; a
           longer text is cut, whole on hover. -->
      <p class="status" aria-live="polite" title={statusText}>
        {#if formatError}
          <span class="bad">Ce n'est pas du JSON valide : impossible de le formater.</span>
        {:else if failed}
          <span class="bad">Le serveur n'a pas pu vérifier le message : {failed}</span>
        {:else if result?.error}
          <span class="bad"
            >✕ {#if result.error.field}<code>{result.error.field}</code>{" : "}{/if}{result.error.message}</span
          >
        {:else if result?.message}
          <span class="good">✓ Message valide</span>
        {/if}
      </p>
      <!-- The buttons sit in the editor's top right corner. -->
      <div class="editor">
        <textarea
          bind:this={editor}
          class="mono"
          spellcheck="false"
          aria-label="JSON du message"
          placeholder={'{ "title": "…", "content": "…" }'}
          rows={EXAMPLE_ROWS}
          value={text}
          oninput={(e) => setText((e.currentTarget as HTMLTextAreaElement).value)}
          onpointerdown={() => (pressHeight = editor?.offsetHeight ?? null)}
        ></textarea>
        <div class="buttons">
          {#if text.trim() === ""}
            <button class="btn small" type="button" onclick={() => setText(EXAMPLES[draft.format])}>Exemple</button>
          {:else}
            <button class="btn small" type="button" onclick={format}>Formater</button>
            <!-- A first click asks; clicking anywhere else (or Escape) takes it back. -->
            <button
              class="btn small clear"
              class:confirming={clearing}
              type="button"
              onclick={() => (clearing ? (setText(""), (clearing = false)) : (clearing = true))}
              onblur={() => (clearing = false)}
              onkeydown={(e) => e.key === "Escape" && (clearing = false)}
            >
              {clearing ? "Confirmer" : "Vider"}
            </button>
          {/if}
        </div>
      </div>
    </div>

    <div class="pane">
      <div class="pane-head">
        <span class="label">Rendu</span>
      </div>
      <!-- Its own reserved line, level with the status: both panes start together. -->
      <p class="status where" title={whereText}>
        {#if shown?.channel}Dans <strong>#{shown.channel}</strong>{/if}
        {#if result && result.ignored.length > 0}
          {#if shown?.channel}{" · "}{/if}Champs ignorés :
          {#each result.ignored as f, i (f)}{#if i > 0}{", "}{/if}<code>{f}</code>{/each}
        {/if}
      </p>
      <div class="render" class:stale={!!result?.error || !!failed}>
        {#if shown}
          <div class="message">
            <MessageItem message={shown.message} readonly />
          </div>
          {#if hidden > 0}
            <p class="note">
              {hidden === 1 ? "Une image n'est pas affichée" : `${hidden} images ne sont pas affichées`} : Héraut les
              télécharge à l'envoi.
            </p>
          {/if}
          {#if shown.message.thread_key}
            <p class="note">
              Fil <code>{shown.message.thread_key}</code> : à l'envoi, il remplace le message précédent de ce fil.
            </p>
          {/if}
          {#if shown.resolveTone}
            <p class="note">tone=auto : il passera en succès s'il résout une alerte de son fil.</p>
          {/if}
        {:else}
          <p class="hint-text empty">Le rendu s'affiche ici.</p>
        {/if}
      </div>
    </div>
  </div>
</section>

<style>
  h2 {
    margin: 0 0 0.25rem;
  }
  .controls {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0.75rem;
    margin: 1rem 0 0.5rem;
  }
  .panes .pane {
    gap: 0.35rem;
  }
  .controls .field {
    min-width: 11rem;
  }
  .pane-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 1.75rem;
  }
  .pane-head .label {
    font-size: 0.75rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--text-muted);
  }
  .editor {
    position: relative;
    display: flex;
    flex-direction: column;
  }
  .buttons {
    position: absolute;
    top: 0.4rem;
    right: 0.6rem;
    display: flex;
    gap: 0.5rem;
  }
  /* Faint at rest, so the text stays readable; plain when the editor is
     hovered or in use, or while Vider asks. Always plain on touch screens. */
  @media (hover: hover) {
    .buttons {
      opacity: 0.35;
      transition: opacity 150ms ease-out;
    }
    .editor:hover .buttons,
    .editor:focus-within .buttons,
    .buttons:has(.confirming) {
      opacity: 1;
    }
  }
  @media (hover: hover) and (prefers-reduced-motion: reduce) {
    .buttons {
      transition: none;
    }
  }
  /* Clearing loses the text: outlined in red (local until the buttons
     get their own variants). */
  /* Over the editor: the page's background and a thin border set them off
     from it, opaque so that the text scrolled under them does not show.
     The border takes 1px off each side: the usual size. */
  .buttons .btn {
    background: var(--bg);
    border: 1px solid var(--border);
    padding: calc(0.2rem - 1px) calc(0.5rem - 1px);
  }
  .btn.clear {
    border-color: var(--danger);
    color: var(--danger);
  }
  /* Wide enough for "Confirmer": Formater does not move. */
  .btn.clear {
    min-width: 5.5rem;
    justify-content: center;
  }
  .buttons .btn.clear.confirming {
    background: var(--danger);
    color: #fff;
  }
  .btn.clear:not(.confirming):hover {
    background: color-mix(in srgb, var(--danger) 12%, var(--bg));
    filter: none;
  }
  .panes {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 1rem;
    margin-top: 0.75rem;
  }
  @media (max-width: 760px) {
    .panes {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .pane {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    min-width: 0;
  }
  textarea {
    /* Height set by fit(); never smaller than a few lines. */
    min-height: 10rem;
    resize: vertical;
    font-size: 0.95rem;
    line-height: 1.45;
    tab-size: 2;
  }
  .render {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    transition: opacity 150ms ease-out;
  }
  .render.stale {
    opacity: 0.45;
  }
  /* The message's own background (tone, hover) goes to the frame's edge. */
  .message {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    overflow: hidden;
  }
  /* Alone here: no gap that spaces a tinted message from its neighbours. */
  .message :global(.message) {
    margin: 0;
  }
  .where {
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .empty {
    margin: 0;
    padding: 1rem;
    border: 1px dashed var(--border);
    border-radius: var(--radius);
    text-align: center;
  }
  .status {
    margin: 0;
    height: 1.4em;
    line-height: 1.4em;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-size: 0.85rem;
  }
  .good {
    color: var(--ok);
  }
  .bad {
    color: var(--danger);
  }
  .note {
    margin: 0;
    font-size: 0.85rem;
    color: var(--text-muted);
  }
  @media (prefers-reduced-motion: reduce) {
    .render {
      transition: none;
    }
  }
</style>
