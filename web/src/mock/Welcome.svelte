<script lang="ts">
  // The online demo's first screen, framed as the login card: what the
  // demo is, and the language of its interface and of its data (the
  // channels and messages are made in it).
  import Segmented from "../components/Segmented.svelte";
  import Icon from "../components/Icon.svelte";
  import { i18n, setLanguage, systemLanguage, t, type LangPref } from "../lib/i18n.svelte";

  let { onstart }: { onstart: () => void } = $props();

  const languages = $derived<{ value: LangPref; label: string; lang?: string }[]>([
    { value: "auto", label: t("appearance.language.auto") },
    { value: "en", label: "English", lang: "en" },
    { value: "fr", label: "Français", lang: "fr" },
  ]);
  const autoHint = $derived(
    t("demo.welcome.languageAuto", {
      language: t(systemLanguage() === "fr" ? "appearance.language.name.fr" : "appearance.language.name.en"),
    }),
  );
</script>

<div class="gate">
  <div class="card">
    <div class="brand">
      <!-- The pennant of web/icons, its H cut out. -->
      <svg width="36" height="36" viewBox="0 0 64 64" aria-hidden="true"
        ><path
          fill="var(--logo)"
          fill-rule="evenodd"
          d="M16 12H48V52L40 45 32 52 24 45 16 52ZM23.75 20.75H28.25V29.75H35.75V20.75H40.25V43.25H35.75V34.25H28.25V43.25H23.75Z"
        /></svg
      >
      <h1>Héraut</h1>
    </div>
    <h2>{t("demo.welcome.title")}</h2>
    <p class="muted">{t("demo.welcome.text")}</p>
    <div class="field">
      <span class="label" id="demo-lang">{t("demo.welcome.language")}</span>
      <Segmented value={i18n.pref} labelledby="demo-lang" options={languages} onchange={(v) => setLanguage(v)} />
      <small>{t("demo.welcome.languageHint")}</small>
      {#if i18n.pref === "auto"}<small>{autoHint}</small>{/if}
    </div>
    <button class="btn primary wide" onclick={onstart}>{t("demo.welcome.open")}</button>
  </div>
  <!-- Where the login card shows its server: the project. -->
  <a class="repo" href="https://github.com/Nyrrell/heraut" target="_blank" rel="noopener"
    >{t("demo.welcome.repo")}<Icon name="external" size={13} /></a
  >
</div>

<style>
  .gate {
    display: grid;
    place-items: center;
    align-content: center;
    gap: 16px;
    min-height: 100vh;
    min-height: 100dvh;
    padding: 1rem;
    background: var(--bg);
  }
  .card {
    width: min(100%, 26rem);
    padding: 32px;
    border: 1px solid var(--border);
    border-radius: 16px;
    background: var(--bg-raised);
    /* Read at a glance: a size above the app's body text. */
    font-size: 0.9375rem;
    line-height: 1.375rem;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 16px;
  }
  h1 {
    margin: 0;
    color: var(--text-strong);
    font-size: 1.5rem;
    line-height: 2rem;
  }
  h2 {
    margin: 0 0 6px;
    color: var(--text-strong);
    font-size: 1.0625rem;
  }
  .muted {
    margin: 0;
    color: var(--text-muted);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 20px;
  }
  /* The choice across the card, its buttons sharing it (as on a phone). */
  .field :global(.segmented) {
    display: flex;
  }
  .field :global(.segmented label) {
    flex: 1;
    min-height: 34px;
    font-size: 0.875rem;
  }
  .label {
    font-weight: 600;
    color: var(--text-strong);
  }
  small {
    color: var(--text-muted);
    font-size: 0.875rem;
    line-height: 1.25rem;
  }
  .repo {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--text-muted);
    font-size: 0.875rem;
  }
  .wide {
    width: 100%;
    height: 40px;
    justify-content: center;
    margin-top: 24px;
  }
</style>
