<script lang="ts">
  // In the online demo, in place of a setting that needs a real server:
  // what it does in heraut.
  import EmptyState from "./EmptyState.svelte";
  import Icon, { type IconName } from "./Icon.svelte";
  import { t } from "../lib/i18n.svelte";

  let { glyph, text }: { glyph: IconName; text: string } = $props();
</script>

<div class="unavailable">
  <EmptyState title={t("demo.unavailable")} compact>
    {#snippet icon()}<Icon name={glyph} size={20} />{/snippet}
    {#snippet hint()}{text}{/snippet}
  </EmptyState>
</div>

<style>
  .unavailable {
    border: 1px dashed var(--border);
    border-radius: 12px;
    padding: 8px;
  }
</style>
