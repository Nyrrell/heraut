<script lang="ts">
  // Step 6a: a plain version (color bar, author, title, text, fields).
  // The full Discord layout comes in step 6b.
  import { cssColor } from "../lib/format";
  import type { Embed } from "../lib/types";

  let { embed: e }: { embed: Embed } = $props();
</script>

<div class="embed" style:border-left-color={cssColor(e.color, "var(--border)")}>
  {#if e.author}<div class="author">{e.author.name}</div>{/if}
  {#if e.title}
    <div class="title">
      {#if e.url}<a href={e.url} target="_blank" rel="noopener noreferrer">{e.title}</a>{:else}{e.title}{/if}
    </div>
  {/if}
  {#if e.description}<div class="text">{e.description}</div>{/if}
  {#each e.fields ?? [] as f, i (i)}
    <div class="field"><strong>{f.name}</strong> <span class="text">{f.value}</span></div>
  {/each}
  {#if e.footer}<div class="footer">{e.footer.text}</div>{/if}
</div>

<style>
  .embed {
    max-width: 520px;
    margin-top: 0.35rem;
    padding: 0.5rem 0.75rem;
    border-left: 4px solid;
    border-radius: 4px;
    background: var(--bg-embed);
  }
  .author {
    font-size: 0.85rem;
    font-weight: 600;
  }
  .title {
    font-weight: 700;
    color: var(--text-strong);
  }
  .text {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .footer {
    margin-top: 0.35rem;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
</style>
