<script lang="ts">
  // A secret shown once (new token, pairing code), with copy buttons.
  import type { Usage } from "../lib/settings";
  import Icon from "../components/Icon.svelte";
  import { t } from "../lib/i18n.svelte";

  let { title, items, note, close }: { title: string; items: Usage[]; note: string; close: () => void } = $props();

  let copied = $state<number | null>(null);

  async function copy(i: number, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = i;
      setTimeout(() => (copied = copied === i ? null : copied), 2000);
    } catch {
      copied = null; // no clipboard (plain http): the text stays selectable
    }
  }
</script>

<div class="panel secret" role="status">
  <strong>{title}</strong>
  <p class="form-warn">{note}</p>
  {#each items as u, i (u.label)}
    <div class="item">
      <span class="label">{u.label}</span>
      <div class="value">
        <code class="mono">{u.text}</code>
        <button class="btn small" onclick={() => copy(i, u.text)}
          >{#if copied === i}<Icon name="check" size={14} />{t("common.copied")}{:else}{t("common.copy")}{/if}</button
        >
      </div>
    </div>
  {/each}
  <div class="actions-row">
    <button class="btn primary" onclick={close}>{t("secret.done")}</button>
  </div>
</div>

<style>
  .secret {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    margin-bottom: 1rem;
    border: 1px solid var(--accent);
  }
  .label {
    font-size: 0.75rem;
    font-weight: 700;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .value {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }
  code {
    flex: 1;
    min-width: 0;
    padding: 0.4rem 0.5rem;
    border-radius: 4px;
    background: var(--bg-deep);
    overflow-wrap: anywhere;
    user-select: all;
  }
</style>
