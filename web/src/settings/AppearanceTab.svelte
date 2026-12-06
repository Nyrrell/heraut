<script lang="ts">
  // The look of the interface on this device: applied at once, kept in
  // this browser (lib/appearance.ts).
  import { DEMO, demoData } from "../lib/demo";
  import {
    apply,
    DEFAULT_APPEARANCE,
    load,
    save,
    systemTheme,
    TONE_VARS,
    THEME_BG,
    ACCENTS,
    type AccentName,
    contrast,
    type Appearance,
    type Density,
    type Theme,
    type TextSize,
    type ToneName,
  } from "../lib/appearance";
  import type { Message } from "../lib/types";
  import MessageItem from "../components/MessageItem.svelte";
  import { i18n, setClock, setLanguage, systemClock, systemLanguage, t, type ClockPref, type LangPref } from "../lib/i18n.svelte";
  import { inApp } from "../lib/native";
  import Segmented from "../components/Segmented.svelte";
  import Icon from "../components/Icon.svelte";

  let a = $state<Appearance>(load());

  function set(change: Partial<Appearance>) {
    a = { ...a, ...change };
    apply(a);
    save(a);
  }
  // The system's theme, followed live while this tab is open.
  let system = $state(systemTheme());
  $effect(() => {
    const mq = matchMedia("(prefers-color-scheme: light)");
    const update = () => (system = systemTheme());
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  });
  // The tones of the theme shown: each theme has its own.
  const toneTheme = $derived<"dark" | "light">(a.theme === "auto" ? system : a.theme);
  const toneKey = $derived(toneTheme === "light" ? "tonesLight" : "tones");
  const toneDefault = (name: ToneName) => (toneTheme === "light" ? TONE_VARS[name].light : TONE_VARS[name].color);
  function setTone(name: ToneName, color: string | null) {
    const tones = { ...a[toneKey] };
    if (color === null || color === toneDefault(name)) delete tones[name];
    else tones[name] = color;
    set({ [toneKey]: tones });
  }
  function reset() {
    set({ ...DEFAULT_APPEARANCE, tones: {}, tonesLight: {} });
  }
  const ratio = (c: string) => contrast(c, THEME_BG[toneTheme]).toLocaleString(i18n.lang, { maximumFractionDigits: 1, minimumFractionDigits: 1 });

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

<section class="form-rows">
  <p class="hint-text">{t("appearance.hint")}</p>

  <div class="frow">
    <span class="flabel" id="ap-theme">{t("appearance.theme")}</span>
    <div class="fctl">
      <Segmented value={a.theme} labelledby="ap-theme" options={themes.map((o) => ({ value: o.id, label: o.label }))} onchange={(v) => set({ theme: v })} />
      <small>{themeHint}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="ap-accent">{t("appearance.accent")}</span>
    <div class="fctl">
      <div class="accents" role="radiogroup" aria-labelledby="ap-accent">
        {#each Object.keys(ACCENTS) as AccentName[] as name (name)}
          <button
            type="button"
            class="accent"
            role="radio"
            aria-checked={a.accent === name}
            aria-label={t(`appearance.accent.${name}`)}
            title={t(`appearance.accent.${name}`)}
            style:--swatch={toneTheme === "light" ? ACCENTS[name].light : ACCENTS[name].dark}
            onclick={() => set({ accent: name })}
          ></button>
        {/each}
      </div>
      <!-- What takes the accent, as it shows with the one chosen. -->
      <div class="accent-sample" aria-hidden="true">
        <span class="btn primary">{t("appearance.accent.sample.button")}</span>
        <span class="sample-link">{t("appearance.accent.sample.link")}</span>
        <span class="sample-tag"><Icon name="bookmark" size={13} />{t("message.todo")}</span>
      </div>
      <small>{t("appearance.accent.hint")}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="ap-lang">{t("appearance.language")}</span>
    <div class="fctl">
      <Segmented
        value={i18n.pref}
        labelledby="ap-lang"
        options={languages.map((o) => ({ value: o.id, label: o.label, lang: o.id === "auto" ? undefined : o.id }))}
        onchange={(v) => setLanguage(v)}
      />
      <small>{autoHint}</small>
      {#if DEMO}
        <small>{t("demo.language.note")}</small>
        {#if i18n.lang !== demoData.lang}
          <button class="btn restart" onclick={() => location.reload()}>{t("demo.language.restart")}</button>
        {/if}
      {/if}
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="ap-clock">{t("appearance.clock")}</span>
    <div class="fctl">
      <Segmented value={i18n.clock} labelledby="ap-clock" options={clocks.map((o) => ({ value: o.id, label: o.label }))} onchange={(v) => setClock(v)} />
      <small>{clockHint}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="ap-text">{t("appearance.text")}</span>
    <div class="fctl">
      <Segmented value={a.text} labelledby="ap-text" options={text.map((o) => ({ value: o.id, label: o.label }))} onchange={(v) => set({ text: v })} />
      <small>{t("appearance.text.hint")}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="ap-density">{t("appearance.density")}</span>
    <div class="fctl">
      <Segmented value={a.density} labelledby="ap-density" options={density.map((o) => ({ value: o.id, label: o.label }))} onchange={(v) => set({ density: v })} />
      <small>{t("appearance.density.hint")}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="ap-tones">{t("appearance.tones")}</span>
    <div class="fctl">
      <small
        >{t("appearance.tones.which", {
          theme: t(toneTheme === "light" ? "appearance.theme.name.light" : "appearance.theme.name.dark"),
          other: t(toneTheme === "light" ? "appearance.theme.name.dark" : "appearance.theme.name.light"),
        })}</small
      >
      <ul class="tones" aria-labelledby="ap-tones">
        {#each tones as [name] (name)}
          {@const own = a[toneKey][name]}
          {@const c = own ?? toneDefault(name)}
          {@const low = contrast(c, THEME_BG[toneTheme]) < 4.5}
          <li>
            <label class="swatch" style:background={c} title={t("appearance.tones.pick", { name: t(`appearance.tone.${name}`) })}>
              <input
                class="sr-only"
                type="color"
                value={c}
                aria-label={t("appearance.tones.pick", { name: t(`appearance.tone.${name}`) })}
                oninput={(e) => setTone(name, e.currentTarget.value)}
              />
            </label>
            <span class="tone-name">{t(`appearance.tone.${name}`)}</span>
            <span class="mono hex">{c}</span>
            {#if own}
              <button
                class="reset"
                type="button"
                title={t("appearance.tones.default")}
                aria-label={t("appearance.tones.resetOne", { name: t(`appearance.tone.${name}`) })}
                onclick={() => setTone(name, null)}><Icon name="reopen" size={16} /></button
              >
            {/if}
            <!-- Only when it reads poorly; the ratio itself on hover. -->
            {#if low}
              <span class="ratio" title={t("appearance.tones.contrast", { ratio: ratio(c) })}>
                <Icon name="toneWarning" size={14} />{t("appearance.tones.low")}
              </span>
            {/if}
          </li>
        {/each}
      </ul>
      <small>{t("appearance.tones.hint")}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel">{t("appearance.preview")}</span>
    <div class="fctl">
      <div class="preview">
        {#each preview as m (m.id)}<MessageItem message={m} readonly />{/each}
      </div>
    </div>
  </div>
  <div class="frow">
    <span></span>
    <div class="fctl">
      <button class="btn" type="button" onclick={reset}>{t("appearance.reset")}</button>
    </div>
  </div>
</section>

<style>
  /* Accents: round swatches in the shade of the theme shown, the chosen
     one ringed. */
  .accents {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .accent {
    width: 28px;
    height: 28px;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 50%;
    background: var(--swatch);
    cursor: pointer;
  }
  /* Framed as the preview below, set apart from the swatches. */
  .accent-sample {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px;
    width: fit-content;
    max-width: 100%;
    margin-top: 10px;
    padding: 12px 16px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    pointer-events: none;
  }
  .sample-link {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  /* As the "To do" label of a message. */
  .sample-tag {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 10px;
    border: 1px solid color-mix(in srgb, var(--accent) 60%, transparent);
    border-radius: 6px;
    background: color-mix(in srgb, var(--accent) 10%, transparent);
    color: var(--accent);
    font-size: 0.75rem;
    font-weight: 550;
  }
  .accent[aria-checked="true"] {
    box-shadow:
      0 0 0 2px var(--bg),
      0 0 0 4px var(--swatch);
  }
  .hint-text {
    margin: 0 0 4px;
  }
  /* Four tiles, two by two; a warning or a reset only when there is one. */
  .tones {
    list-style: none;
    margin: 4px 0 0;
    padding: 0;
    width: 100%;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .tones li {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr) auto;
    grid-template-areas:
      "swatch name reset"
      "swatch hex reset"
      "ratio ratio ratio";
    column-gap: 10px;
    align-items: center;
    padding: 10px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg-raised);
  }
  /* The colour itself is the button that opens the picker. */
  .swatch {
    grid-area: swatch;
    width: 28px;
    height: 28px;
    border-radius: 7px;
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--text-strong) 20%, transparent);
    cursor: pointer;
  }
  .swatch:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .tone-name {
    grid-area: name;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.875rem;
    color: var(--text-strong);
    font-weight: 550;
  }
  .hex {
    grid-area: hex;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .reset {
    grid-area: reset;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .reset:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .ratio {
    grid-area: ratio;
    display: flex;
    align-items: flex-start;
    gap: 4px;
    margin-top: 8px;
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--warn-strong);
  }
  .ratio :global(svg) {
    flex: none;
    margin-top: 1px;
  }
  @media (max-width: 760px) {
    .reset {
      width: 36px;
      height: 36px;
    }
  }
  .preview {
    width: 100%;
    padding: 18px 16px 2px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    color: var(--text);
    overflow: hidden;
    pointer-events: none;
    container-type: inline-size;
  }
</style>
