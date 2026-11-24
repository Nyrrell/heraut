<script lang="ts">
  // /demo: reference messages rendered by the real components, without
  // a session. Used to check the rendering on PC and mobile.
  import MessageItem from "../components/MessageItem.svelte";
  import { samples } from "./fixtures";

  const list = samples(location.origin);
</script>

<div class="demo">
  <header>
    <h1>Démonstration du rendu</h1>
    <p>Messages de référence affichés par les composants de l'application. <a href="/">Retour à Héraut</a></p>
  </header>
  {#each list as s (s.message.id)}
    <section>
      {#if s.label}<h2>{s.label}</h2>{/if}
      <MessageItem message={s.message} readonly />
    </section>
  {/each}
</div>

<style>
  .demo {
    max-width: 900px;
    height: 100%;
    margin: 0 auto;
    padding: 1rem 0 3rem;
    overflow-y: auto;
  }
  header,
  h2 {
    padding: 0 1rem;
  }
  h1 {
    margin: 0 0 0.25rem;
    font-size: 1.4rem;
    color: var(--text-strong);
  }
  header p {
    margin: 0;
    color: var(--text-muted);
  }
  section {
    margin-top: 1.5rem;
    border-top: 1px solid var(--border);
  }
  /* Without a label: same group as the previous sample. */
  section:not(:has(h2)) {
    margin-top: 0;
    border-top: 0;
  }
  h2 {
    margin: 0.75rem 0 0;
    font-size: 0.75rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--text-faint);
  }
</style>
