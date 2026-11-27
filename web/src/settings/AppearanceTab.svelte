<script lang="ts">
  // The look of the interface on this device: applied at once, kept in
  // this browser (lib/appearance.ts).
  import {
    apply,
    DEFAULT_APPEARANCE,
    load,
    save,
    TONE_VARS,
    type Appearance,
    type Density,
    type TextSize,
    type Tinted,
    type ToneName,
  } from "../lib/appearance";
  import type { Message } from "../lib/types";
  import MessageItem from "../components/MessageItem.svelte";

  let a = $state<Appearance>(load());

  function set(change: Partial<Appearance>) {
    a = { ...a, ...change };
    apply(a);
    save(a);
  }
  function setTone(name: ToneName, color: string | null) {
    const tones = { ...a.tones };
    if (color === null || color === TONE_VARS[name].color) delete tones[name];
    else tones[name] = color;
    set({ tones });
  }
  function reset() {
    set({ ...DEFAULT_APPEARANCE, tones: {} });
  }

  const tinted: { id: Tinted; label: string }[] = [
    { id: "flush", label: "Collés" },
    { id: "spaced", label: "Espacés" },
    { id: "cards", label: "Cartes" },
  ];
  const density: { id: Density; label: string }[] = [
    { id: "compact", label: "Compacte" },
    { id: "normal", label: "Normale" },
    { id: "airy", label: "Aérée" },
  ];
  const text: { id: TextSize; label: string }[] = [
    { id: "small", label: "Petit" },
    { id: "normal", label: "Normal" },
    { id: "large", label: "Grand" },
  ];
  const tones = Object.entries(TONE_VARS) as [ToneName, (typeof TONE_VARS)[ToneName]][];

  // A few messages to see the effect.
  const now = Date.now();
  const sample = (id: number, title: string, content: string, tone?: Message["tone"], priority: Message["priority"] = "normal"): Message => ({
    id,
    channel_id: 0,
    priority,
    tone,
    title,
    content,
    content_format: "text",
    embeds: null,
    created_at: now - (10 - id) * 60_000,
  });
  const preview = [
    sample(1, "Température salon", "20 °C"),
    sample(2, "Disque /data à 91 %", "Seuil d'alerte : 90 %", "warning"),
    sample(3, "api.lan injoignable", "Délai dépassé après 10 s", "error", "urgent"),
    sample(4, "api.lan rétabli", "Rétabli après 17 min", "success"),
    sample(5, "Sauvegarde NAS", "Démarrée, 412 Go à traiter", "info"),
  ];
</script>

<section>
  <h2>Apparence</h2>
  <p class="hint-text">Propre à cet appareil, appliquée tout de suite.</p>

  <div class="grid">
    <div class="field">
      <span>Messages teintés</span>
      <div class="seg" role="group" aria-label="Messages teintés">
        {#each tinted as o (o.id)}
          <button type="button" aria-pressed={a.tinted === o.id} onclick={() => set({ tinted: o.id })}>{o.label}</button>
        {/each}
      </div>
      <small>Comment les messages colorés se suivent.</small>
    </div>
    <div class="field">
      <span>Densité</span>
      <div class="seg" role="group" aria-label="Densité">
        {#each density as o (o.id)}
          <button type="button" aria-pressed={a.density === o.id} onclick={() => set({ density: o.id })}>{o.label}</button>
        {/each}
      </div>
      <small>L'espace autour du texte de chaque message.</small>
    </div>
    <div class="field">
      <span>Taille du texte</span>
      <div class="seg" role="group" aria-label="Taille du texte">
        {#each text as o (o.id)}
          <button type="button" aria-pressed={a.text === o.id} onclick={() => set({ text: o.id })}>{o.label}</button>
        {/each}
      </div>
      <small>Toute l'interface.</small>
    </div>
  </div>

  <div class="field tones">
    <span>Couleurs des tonalités</span>
    <ul>
      {#each tones as [name, t] (name)}
        <li>
          <input
            id="tone-{name}"
            type="color"
            value={a.tones[name] ?? t.color}
            oninput={(e) => setTone(name, e.currentTarget.value)}
          />
          <label for="tone-{name}">{t.label}</label>
          {#if a.tones[name]}
            <button class="btn ghost small" type="button" onclick={() => setTone(name, null)}>Par défaut</button>
          {/if}
        </li>
      {/each}
    </ul>
    <small>Messages, pastilles de l'accueil et de l'aperçu, filtres de la recherche. Le reste de l'interface garde ses couleurs.</small>
  </div>

  <div class="field">
    <span>Aperçu</span>
    <div class="preview">
      {#each preview as m (m.id)}<MessageItem message={m} readonly />{/each}
    </div>
  </div>

  <div class="actions-row">
    <button class="btn ghost" type="button" onclick={reset}>Tout remettre par défaut</button>
  </div>
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }
  h2 {
    margin: 0;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .hint-text {
    margin: -0.75rem 0 0;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: 1rem 1.5rem;
  }
  .seg {
    display: inline-flex;
    align-self: flex-start;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
  }
  .seg button {
    border: 0;
    background: transparent;
    color: var(--text);
    font: inherit;
    font-size: 0.875rem;
    padding: 0.4rem 0.8rem;
    cursor: pointer;
  }
  .seg button + button {
    border-left: 1px solid var(--border);
  }
  .seg button:hover {
    background: var(--bg-hover);
  }
  .seg button[aria-pressed="true"] {
    background: var(--accent);
    color: var(--accent-text);
  }
  .tones ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1.5rem;
  }
  .tones li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2rem;
  }
  .tones input {
    width: 2rem;
    height: 2rem;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: none;
    cursor: pointer;
  }
  .preview {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    padding: 0.25rem 0;
    overflow: hidden;
    pointer-events: none;
  }
  .preview > :global(.message:first-child) {
    border-top-color: transparent;
  }
</style>
