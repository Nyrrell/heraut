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

<div class="secret" role="status">
  <div class="title"><span class="ok" aria-hidden="true"><Icon name="check" size={18} /></span>{title}</div>
  {#each items as u, i (u.label)}
    <div class="item">
      {#if items.length > 1}<span class="label">{u.label}</span>{/if}
      <div class="value">
        <code class="mono" aria-label={u.label}>{u.text}</code>
        <button class="btn" onclick={() => copy(i, u.text)}
          ><Icon name={copied === i ? "check" : "copy"} size={16} />{copied === i ? t("common.copied") : t("common.copy")}</button
        >
      </div>
    </div>
  {/each}
  <p class="note"><span class="warn" aria-hidden="true"><Icon name="toneWarning" size={16} /></span>{note}</p>
  <div class="actions-row">
    <button class="btn primary" onclick={close}>{t("secret.done")}</button>
  </div>
</div>

<style>
  /* Framed in the success green: something was made, keep it now. */
  .secret {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-bottom: 16px;
    padding: 16px;
    border: 1px solid color-mix(in srgb, var(--ok) 45%, transparent);
    border-radius: 12px;
    background: color-mix(in srgb, var(--ok) 7%, var(--bg-raised));
  }
  .title {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 550;
    color: var(--text-strong);
  }
  .ok {
    display: inline-flex;
    color: var(--ok);
  }
  .item {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .label {
    font-size: 0.75rem;
    font-weight: 550;
    color: var(--text-muted);
  }
  .value {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }
  code {
    flex: 1;
    min-width: 0;
    min-height: 36px;
    padding: 8px 12px;
    border: 1px solid var(--field-border);
    border-radius: 8px;
    background: var(--bg);
    font-size: 0.8125rem;
    line-height: 1.25rem;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .note {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0;
    font-size: 0.8125rem;
    color: var(--text);
  }
  .warn {
    display: inline-flex;
    flex: none;
    margin-top: 1px;
    color: var(--tone-warning);
  }
</style>
