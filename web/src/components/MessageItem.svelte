<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { safeUrl } from "../lib/embed";
  import { fullDate, shortDate } from "../lib/format";
  import type { Message } from "../lib/types";
  import Content from "./Content.svelte";
  import Embed from "./Embed.svelte";

  // readonly hides the actions (demo page).
  let { message: m, readonly = false }: { message: Message; readonly?: boolean } = $props();
  let confirming = $state(false);
  const clickUrl = $derived(safeUrl(m.click_url));

  const priorityLabel = { urgent: "Urgent", silent: "Silencieux", normal: "" };
</script>

<article class="message {m.priority}" id="m{m.id}">
  <div class="head">
    {#if m.author_name}<span class="author">{m.author_name}</span>{/if}
    {#if m.title}<span class="title">{m.title}</span>{/if}
    {#if m.priority !== "normal"}<span class="priority">{priorityLabel[m.priority]}</span>{/if}
    <time datetime={new Date(m.created_at).toISOString()} title={fullDate(m.created_at)}>{shortDate(m.created_at)}</time>
    <span class="actions">
      {#if clickUrl}
        <a href={clickUrl} target="_blank" rel="noopener noreferrer" title={clickUrl}>Ouvrir</a>
      {/if}
      {#if !readonly}
        {#if confirming}
          <button class="danger" onclick={() => app.deleteMessage(m.id)}>Confirmer</button>
          <button onclick={() => (confirming = false)}>Annuler</button>
        {:else}
          <button onclick={() => (confirming = true)} title="Supprimer ce message">Supprimer</button>
        {/if}
      {/if}
    </span>
  </div>
  {#if m.content}
    <Content text={m.content} format={m.content_format} />
  {/if}
  {#each m.embeds ?? [] as e, i (i)}
    <Embed embed={e} />
  {/each}
</article>

<style>
  .message {
    position: relative;
    padding: 0.35rem 1rem 0.35rem calc(1rem + 3px);
    margin-top: 0.4rem;
    border-left: 3px solid transparent;
  }
  .message:hover {
    background: var(--bg-hover);
  }
  .message.urgent {
    border-left-color: var(--danger);
    background: color-mix(in srgb, var(--danger) 6%, transparent);
  }
  .message.silent {
    opacity: 0.85;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 0.5rem;
  }
  .author,
  .title {
    font-weight: 600;
    color: var(--text-strong);
  }
  .author + .title {
    font-weight: 500;
    color: var(--text);
  }
  .priority {
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    padding: 0 0.35rem;
    border-radius: 3px;
    background: var(--bg-deep);
    color: var(--text-muted);
  }
  .urgent .priority {
    background: var(--danger);
    color: #fff;
  }
  time {
    font-size: 0.75rem;
    color: var(--text-faint);
  }
  .actions {
    margin-left: auto;
    display: flex;
    gap: 0.5rem;
    font-size: 0.75rem;
    visibility: hidden;
  }
  .message:hover .actions,
  .message:focus-within .actions {
    visibility: visible;
  }
  .actions button {
    color: var(--text-muted);
  }
  .actions button:hover {
    color: var(--text);
  }
  .actions .danger {
    color: var(--danger);
  }
  @media (hover: none) {
    .actions {
      visibility: visible;
    }
  }
</style>
