<script lang="ts">
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  // Channels and categories. The lists come from the live state: the
  // events of every change (from here or another tab) update them.
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { cssColor } from "../lib/format";
  import { channelFields, emptyChannel, MODE_LABELS, retentionLabel, sortByPosition } from "../lib/settings";
  import type { ChannelFields, ChannelState } from "../lib/types";
  import ChannelForm from "./ChannelForm.svelte";

  const categories = $derived(sortByPosition(app.state.categories));
  const channels = $derived(sortByPosition(app.state.channels));
  const categoryName = (id: number | null) => categories.find((c) => c.id === id)?.name ?? "sans catégorie";

  // Which form is open: "new", a channel id, or none.
  let editing = $state<"new" | number | null>(null);
  let deleting = $state<number | null>(null);
  let deletingCategory = $state<number | null>(null);
  let channelError = $state<string | null>(null);

  async function createChannel(f: ChannelFields): Promise<string | null> {
    try {
      await api.createChannel(f);
      editing = null;
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function updateChannel(id: number, f: ChannelFields): Promise<string | null> {
    try {
      await api.updateChannel(id, f);
      editing = null;
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function deleteChannel(ch: ChannelState) {
    channelError = null;
    try {
      await api.deleteChannel(ch.id);
      if (app.route.channel === ch.slug) app.go(null);
    } catch (e) {
      channelError = `« ${ch.name} » : ${app.failed(e)}`;
    }
    deleting = null;
  }

  // --- categories ---

  let newCategory = $state("");
  let newIcon = $state("");
  let renaming = $state<number | null>(null);
  let renameValue = $state("");
  let renameIcon = $state("");
  let categoryError = $state<string | null>(null);

  async function addCategory(e: SubmitEvent) {
    e.preventDefault();
    categoryError = null;
    const last = categories.at(-1)?.position ?? -1;
    try {
      await api.createCategory(newCategory, newIcon.trim(), last + 1);
      newCategory = "";
      newIcon = "";
    } catch (err) {
      categoryError = app.failed(err);
    }
  }

  function startRename(id: number, name: string, icon: string) {
    renaming = id;
    renameValue = name;
    renameIcon = icon;
    categoryError = null;
  }

  async function saveCategory(e: SubmitEvent, id: number) {
    e.preventDefault();
    try {
      await api.updateCategory(id, { name: renameValue, icon: renameIcon.trim() });
      renaming = null;
      categoryError = null;
    } catch (err) {
      categoryError = app.failed(err);
    }
  }

  async function deleteCategory(id: number) {
    deletingCategory = null;
    categoryError = null;
    try {
      await api.deleteCategory(id);
    } catch (err) {
      categoryError = app.failed(err);
    }
  }

  const nextPosition = $derived((channels.at(-1)?.position ?? -1) + 1);
</script>

<section>
  <div class="title-row">
    <h2>Salons</h2>
    {#if editing !== "new"}
      <button class="btn primary" onclick={() => (editing = "new")}>Nouveau salon</button>
    {/if}
  </div>

  {#if editing === "new"}
    <ChannelForm
      initial={emptyChannel(nextPosition)}
      {categories}
      creating
      save={createChannel}
      cancel={() => (editing = null)}
    />
  {/if}
  {#if channelError}<p class="form-error" role="alert">{channelError}</p>{/if}

  {#if channels.length === 0}
    <p class="hint-text">Aucun salon pour l'instant.</p>
  {/if}
  <ul class="list">
    {#each channels as ch (ch.id)}
      <li>
        <div class="item">
          <span class="icon" style:color={cssColor(ch.color, "var(--text-faint)")}>{ch.icon || "#"}</span>
          <div class="main">
            <div class="name">
              {ch.name} <span class="mono slug">{ch.slug}</span>
              {#if ch.managed}<span
                  class="tag"
                  title="Déclaré dans un fichier appliqué avec « heraut admin apply » : son slug se change dans ce fichier, et le fichier garde ce qui est modifié ici tant qu'il ne change pas le même réglage"
                  >fichier</span
                >{/if}
            </div>
            <div class="meta">
              {categoryName(ch.category_id)} · {MODE_LABELS[ch.default_mode]} · rétention {retentionLabel(ch.retention_days, ch.retention_count)}
            </div>
          </div>
          <div class="actions-row">
            <button class="btn small" onclick={() => (editing = editing === ch.id ? null : ch.id)}>Modifier</button>
            <!-- A channel declared in a file is deleted by removing it from the file. -->
            {#if !ch.managed}
              <ConfirmButton
                label="Supprimer"
                armed={deleting === ch.id}
                onarm={() => (deleting = ch.id)}
                ondisarm={() => (deleting = null)}
                onconfirm={() => deleteChannel(ch)}
              />
            {/if}
          </div>
          {#if deleting === ch.id}
            <ConfirmText><p>Supprimer le salon et tous ses messages ?</p></ConfirmText>
          {/if}
        </div>
        {#if editing === ch.id}
          <ChannelForm
            initial={channelFields(ch)}
            {categories}
            managed={ch.managed}
            channelId={ch.id}
            save={(f) => updateChannel(ch.id, f)}
            cancel={() => (editing = null)}
          />
        {/if}
      </li>
    {/each}
  </ul>
</section>

<section>
  <h2>Catégories</h2>
  <p class="hint-text">Elles regroupent les salons dans la barre latérale, où elles se rangent en faisant glisser leur titre.
    Supprimer une catégorie garde ses salons.</p>
  {#if categoryError}<p class="form-error" role="alert">{categoryError}</p>{/if}
  <ul class="list">
    {#each categories as c (c.id)}
      <li>
        {#if renaming === c.id}
          <form class="item" onsubmit={(e) => saveCategory(e, c.id)}>
            <input class="icon-input" bind:value={renameIcon} maxlength="32" placeholder="Icône" aria-label="Icône (un emoji)" />
            <input
              class="grow"
              bind:value={renameValue}
              maxlength="100"
              aria-label="Nom"
              required
              disabled={c.managed}
              title={c.managed ? "Déclarée dans un fichier : son nom se modifie dans ce fichier" : undefined}
            />
            <button class="btn primary small" type="submit">Enregistrer</button>
            <button class="btn ghost small" type="button" onclick={() => (renaming = null)}>Annuler</button>
          </form>
        {:else}
          <div class="item">
            <div class="main">
              <div class="name">
                {#if c.icon}<span class="cat-icon">{c.icon}</span>{/if}{c.name}
                {#if c.managed}<span class="tag" title="Déclarée dans un fichier appliqué avec « heraut admin apply » : son nom se modifie dans ce fichier ; son icône et sa place restent libres">fichier</span>{/if}
              </div>
              <div class="meta">
                {channels.filter((ch) => ch.category_id === c.id).length} salon(s)
              </div>
            </div>
            <div class="actions-row">
              <button class="btn small" onclick={() => startRename(c.id, c.name, c.icon ?? "")}>Modifier</button>
              {#if !c.managed}
                <ConfirmButton
                  label="Supprimer"
                  armed={deletingCategory === c.id}
                  onarm={() => (deletingCategory = c.id)}
                  ondisarm={() => (deletingCategory = null)}
                  onconfirm={() => deleteCategory(c.id)}
                />
              {/if}
            </div>
            {#if deletingCategory === c.id}
              <ConfirmText><p>Supprimer la catégorie ? Ses salons restent, sans catégorie.</p></ConfirmText>
            {/if}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  <form class="item add" onsubmit={addCategory}>
    <input class="icon-input" bind:value={newIcon} maxlength="32" placeholder="Icône" aria-label="Icône (un emoji)" />
    <input class="grow" bind:value={newCategory} placeholder="Nouvelle catégorie" maxlength="100" required />
    <button class="btn" type="submit">Ajouter</button>
  </form>
</section>

<style>
  section + section {
    margin-top: 2rem;
  }
  .title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 0.75rem;
  }
  h2 {
    margin: 0 0 0.5rem;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .title-row h2 {
    margin: 0;
  }
  .list {
    list-style: none;
    margin: 0.5rem 0 0;
    padding: 0;
  }
  .list li {
    border-bottom: 1px solid var(--border);
  }
  .list li > :global(.panel) {
    margin-bottom: 0.75rem;
  }
  .item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    padding: 0.6rem 0;
  }
  .icon {
    width: 1.5rem;
    text-align: center;
    font-weight: 700;
    font-size: 1.1rem;
  }
  .main {
    flex: 1;
    min-width: 12rem;
  }
  .name {
    color: var(--text-strong);
    font-weight: 500;
  }
  .slug {
    margin-left: 0.35rem;
    color: var(--text-faint);
  }
  .meta {
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .grow {
    flex: 1;
    min-width: 10rem;
  }
  .add {
    border: 0;
  }
  .icon-input {
    width: 4.5rem;
    text-align: center;
  }
  .cat-icon {
    margin-right: 0.4rem;
  }
</style>
