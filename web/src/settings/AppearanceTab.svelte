<script lang="ts">
  // The look of the interface on this device: applied at once, kept in
  // this browser (lib/appearance.ts).
  import {
    apply,
    DEFAULT_APPEARANCE,
    load,
    save,
    systemTheme,
    TONE_VARS,
    type Appearance,
    type Density,
    type Theme,
    type TextSize,
    type Tinted,
    type ToneName,
  } from "../lib/appearance";
  import type { Message } from "../lib/types";
  import MessageItem from "../components/MessageItem.svelte";
  import { i18n, setClock, setLanguage, systemClock, systemLanguage, t, type ClockPref, type LangPref } from "../lib/i18n.svelte";
  import { inApp } from "../lib/native";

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

  // English and Français stay in their own language: anyone finds them.
  const languages = $derived<{ id: LangPref; label: string }[]>([
    { id: "auto", label: t("appearance.language.auto") },
    { id: "en", label: "English" },
    { id: "fr", label: "Français" },
  ]);
  const autoHint = $derived(
    t(inApp ? "appearance.language.autoHint.phone" : "appearance.language.autoHint.browser", {
      language: t(systemLanguage() === "fr" ? "appearance.language.name.fr" : "appearance.language.name.en"),
    }),
  );
  const themes = $derived<{ id: Theme; label: string }[]>([
    { id: "auto", label: t("appearance.language.auto") },
    { id: "dark", label: t("appearance.theme.dark") },
    { id: "light", label: t("appearance.theme.light") },
  ]);
  // The system's theme, followed live while this tab is open.
  let system = $state(systemTheme());
  $effect(() => {
    const mq = matchMedia("(prefers-color-scheme: light)");
    const update = () => (system = systemTheme());
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  });
  const themeHint = $derived(
    t(inApp ? "appearance.theme.autoHint.phone" : "appearance.theme.autoHint.browser", {
      theme: t(system === "light" ? "appearance.theme.name.light" : "appearance.theme.name.dark"),
    }),
  );
  const clocks = $derived<{ id: ClockPref; label: string }[]>([
    { id: "auto", label: t("appearance.language.auto") },
    { id: "24", label: "24 h" },
    { id: "12", label: "12 h" },
  ]);
  const clockHint = $derived(
    t(inApp ? "appearance.clock.autoHint.phone" : "appearance.clock.autoHint.browser", { clock: systemClock() + " h" }),
  );
  const tinted = $derived<{ id: Tinted; label: string }[]>([
    { id: "flush", label: t("appearance.tinted.flush") },
    { id: "spaced", label: t("appearance.tinted.spaced") },
    { id: "cards", label: t("appearance.tinted.cards") },
  ]);
  const density = $derived<{ id: Density; label: string }[]>([
    { id: "compact", label: t("appearance.density.compact") },
    { id: "normal", label: t("appearance.density.normal") },
    { id: "airy", label: t("appearance.density.airy") },
  ]);
  const text = $derived<{ id: TextSize; label: string }[]>([
    { id: "small", label: t("appearance.text.small") },
    { id: "normal", label: t("appearance.text.normal") },
    { id: "large", label: t("appearance.text.large") },
  ]);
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
  const preview = $derived([
    sample(1, t("appearance.sample.temperature.title"), "20 °C"),
    sample(2, t("appearance.sample.disk.title"), t("appearance.sample.disk.content"), "warning"),
    sample(3, t("appearance.sample.down.title"), t("appearance.sample.down.content"), "error", "urgent"),
    sample(4, t("appearance.sample.recovered.title"), t("appearance.sample.recovered.content"), "success"),
    sample(5, t("appearance.sample.started.title"), t("appearance.sample.started.content"), "info"),
  ]);
</script>

<section>
  <h2>{t("appearance.title")}</h2>
  <p class="hint-text">{t("appearance.hint")}</p>

  <div class="field">
    <span>{t("appearance.theme")}</span>
    <div class="seg" role="group" aria-label={t("appearance.theme")}>
      {#each themes as o (o.id)}
        <button type="button" aria-pressed={a.theme === o.id} onclick={() => set({ theme: o.id })}>{o.label}</button>
      {/each}
    </div>
    <small>{themeHint}</small>
  </div>

  <div class="field">
    <span>{t("appearance.language")}</span>
    <div class="seg" role="group" aria-label={t("appearance.language")}>
      {#each languages as o (o.id)}
        <button type="button" lang={o.id === "auto" ? undefined : o.id} aria-pressed={i18n.pref === o.id} onclick={() => setLanguage(o.id)}
          >{o.label}</button
        >
      {/each}
    </div>
    <small>{autoHint}</small>
  </div>

  <div class="field">
    <span>{t("appearance.clock")}</span>
    <div class="seg" role="group" aria-label={t("appearance.clock")}>
      {#each clocks as o (o.id)}
        <button type="button" aria-pressed={i18n.clock === o.id} onclick={() => setClock(o.id)}>{o.label}</button>
      {/each}
    </div>
    <small>{clockHint}</small>
  </div>

  <div class="grid">
    <div class="field">
      <span>{t("appearance.tinted")}</span>
      <div class="seg" role="group" aria-label={t("appearance.tinted")}>
        {#each tinted as o (o.id)}
          <button type="button" aria-pressed={a.tinted === o.id} onclick={() => set({ tinted: o.id })}>{o.label}</button>
        {/each}
      </div>
      <small>{t("appearance.tinted.hint")}</small>
    </div>
    <div class="field">
      <span>{t("appearance.density")}</span>
      <div class="seg" role="group" aria-label={t("appearance.density")}>
        {#each density as o (o.id)}
          <button type="button" aria-pressed={a.density === o.id} onclick={() => set({ density: o.id })}>{o.label}</button>
        {/each}
      </div>
      <small>{t("appearance.density.hint")}</small>
    </div>
    <div class="field">
      <span>{t("appearance.text")}</span>
      <div class="seg" role="group" aria-label={t("appearance.text")}>
        {#each text as o (o.id)}
          <button type="button" aria-pressed={a.text === o.id} onclick={() => set({ text: o.id })}>{o.label}</button>
        {/each}
      </div>
      <small>{t("appearance.text.hint")}</small>
    </div>
  </div>

  <div class="field tones">
    <span>{t("appearance.tones")}</span>
    <ul>
      {#each tones as [name, tone] (name)}
        <li>
          <input
            id="tone-{name}"
            type="color"
            value={a.tones[name] ?? tone.color}
            oninput={(e) => setTone(name, e.currentTarget.value)}
          />
          <label for="tone-{name}">{t(`appearance.tone.${name}`)}</label>
          {#if a.tones[name]}
            <button class="btn ghost small" type="button" onclick={() => setTone(name, null)}>{t("appearance.tones.default")}</button>
          {/if}
        </li>
      {/each}
    </ul>
    <small>{t("appearance.tones.hint")}</small>
  </div>

  <div class="field">
    <span>{t("appearance.preview")}</span>
    <div class="preview">
      {#each preview as m (m.id)}<MessageItem message={m} readonly />{/each}
    </div>
  </div>

  <div class="actions-row">
    <button class="btn ghost" type="button" onclick={reset}>{t("appearance.reset")}</button>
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
