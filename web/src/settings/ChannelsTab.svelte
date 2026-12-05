<script lang="ts">
  import IconPicker from "../components/IconPicker.svelte";
  import IconGlyph from "../components/IconGlyph.svelte";
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  // Channels and categories. The lists come from the live state: the
  // events of every change (from here or another tab) update them.
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { nextPosition } from "../lib/model";
  import { channelColor } from "../lib/format";
  import { itemPath, NEW_ITEM, settingsPath } from "../lib/router";
  import Icon from "../components/Icon.svelte";
  import { channelFields, emptyChannel, modeLabel, retentionLabel, sortByPosition, takeNewChannelCategory } from "../lib/settings";
  import type { ChannelFields, ChannelState } from "../lib/types";
  import ChannelForm from "./ChannelForm.svelte";
  import { t } from "../lib/i18n.svelte";

  const categories = $derived(sortByPosition(app.state.categories));
  const channels = $derived(sortByPosition(app.state.channels));
  const categoryName = (id: number | null) => categories.find((c) => c.id === id)?.name ?? t("channels.noCategory");

  // The form open, by the address: a channel's slug, or NEW_ITEM.
  const item = $derived(app.route.settingsItem);
  const editing = $derived(item && item !== NEW_ITEM ? channels.find((c) => c.slug === item) : undefined);
  const toList = () => app.navigate(settingsPath("channels"));
  function open(e: MouseEvent, slug: string) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.navigate(itemPath("channels", slug));
  }
  let deleting = $state<number | null>(null);
  let deletingCategory = $state<number | null>(null);
  let channelError = $state<string | null>(null);

  async function createChannel(f: ChannelFields): Promise<string | null> {
    try {
      await api.createChannel(f);
      toList();
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function updateChannel(id: number, f: ChannelFields): Promise<string | null> {
    try {
      await api.updateChannel(id, f);
      toList();
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function deleteChannel(ch: ChannelState) {
    channelError = null;
    try {
      await api.deleteChannel(ch.id);
      if (item) toList();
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
    try {
      await api.createCategory(newCategory, newIcon.trim(), nextPosition(app.state));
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

  const next = $derived(nextPosition(app.state));
  // Opened from a category: the new channel goes in it (taken each time the
  // new channel's form opens).
  const startCategory = $derived(item === NEW_ITEM ? takeNewChannelCategory() : null);
</script>

{#if item === NEW_ITEM}
  <div class="form-card">
    <ChannelForm initial={{ ...emptyChannel(next), category_id: startCategory }} {categories} creating save={createChannel} cancel={toList} />
  </div>
{:else if item}
  {#if editing}
    {@const ch = editing}
    {#key ch.id}
      <div class="form-card">
      <ChannelForm
        initial={channelFields(ch)}
        {categories}
        managed={ch.managed}
        channelId={ch.id}
        save={(f) => updateChannel(ch.id, f)}
        cancel={toList}
        remove={() => deleteChannel(ch)}
      />
      </div>
    {/key}
    {#if channelError}<p class="form-error" role="alert">{channelError}</p>{/if}
  {:else}
    <p class="hint-text">{t("app.noSuchChannel")}</p>
  {/if}
{:else}
<section>
  <!-- On a computer, "Nouveau salon" is beside the page's title. -->
  <a class="btn primary new" href={itemPath("channels", NEW_ITEM)} onclick={(e) => open(e, NEW_ITEM)}>{t("sidebar.menu.newChannel")}</a>
  {#if channelError}<p class="form-error" role="alert">{channelError}</p>{/if}

  {#if channels.length === 0}
    <p class="hint-text">{t("channels.none")}</p>
  {:else}
    <ul class="list channels">
      {#each channels as ch (ch.id)}
        <li>
          <div class="item">
            <span class="icon" style:color={channelColor(ch.color)}><IconGlyph icon={ch.icon} fallback="#" /></span>
            <a class="main" href={itemPath("channels", ch.slug)} onclick={(e) => open(e, ch.slug)} aria-label={t("channelForm.edit", { name: ch.name })}>
              <span class="name">
                <span class="label">{ch.name}</span>
                <span class="mono slug">{ch.slug}</span>
                {#if ch.managed}<span class="tag" title={t("channels.fromFile")}>{t("channels.fileTag")}</span>{/if}
              </span>
              <span class="meta">
                {categoryName(ch.category_id)} · {modeLabel(ch.default_mode)} · {t("channels.retention", {
                  retention: retentionLabel(ch.retention_days, ch.retention_count),
                })}
              </span>
            </a>
            <span class="go"><Icon name="forward" size={18} /></span>
            <div class="buttons">
              <a class="btn small" href={itemPath("channels", ch.slug)} onclick={(e) => open(e, ch.slug)}>{t("common.edit")}</a>
              <!-- A channel declared in a file is deleted by removing it from the file. -->
              {#if !ch.managed}
                <ConfirmButton
                  label={t("common.delete")}
                  armed={deleting === ch.id}
                  onarm={() => (deleting = ch.id)}
                  ondisarm={() => (deleting = null)}
                  onconfirm={() => deleteChannel(ch)}
                />
              {/if}
            </div>
          </div>
          {#if deleting === ch.id}
            <div class="confirm"><ConfirmText><p>{t("channels.deleteConfirm")}</p></ConfirmText></div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

<section>
  <h2>{t("categories.title")}</h2>
  <p class="hint-text">{t("categories.hint")}</p>
  {#if categoryError}<p class="form-error" role="alert">{categoryError}</p>{/if}
  <ul class="list">
    {#each categories as c (c.id)}
      <li>
        {#if renaming === c.id}
          <form class="item" onsubmit={(e) => saveCategory(e, c.id)}>
            <IconPicker bind:value={renameIcon} fallback="" compact />
            <input
              class="grow"
              bind:value={renameValue}
              maxlength="100"
              aria-label={t("common.name")}
              required
              disabled={c.managed}
              title={c.managed ? t("dialog.category.nameFromFile") : undefined}
            />
            <button class="btn primary small" type="submit">{t("common.save")}</button>
            <button class="btn ghost small" type="button" onclick={() => (renaming = null)}>{t("common.cancel")}</button>
          </form>
        {:else}
          <div class="item">
            <div class="main">
              <div class="name">
                {#if c.icon}<span class="cat-icon"><IconGlyph icon={c.icon} /></span>{/if}{c.name}
                {#if c.managed}<span class="tag" title={t("categories.fromFile")}>{t("channels.fileTag")}</span>{/if}
              </div>
              <div class="meta">
                {t("categories.count", { count: channels.filter((ch) => ch.category_id === c.id).length })}
              </div>
            </div>
            <div class="actions-row">
              <button class="btn small" onclick={() => startRename(c.id, c.name, c.icon ?? "")}>{t("common.edit")}</button>
              {#if !c.managed}
                <ConfirmButton
                  label={t("common.delete")}
                  armed={deletingCategory === c.id}
                  onarm={() => (deletingCategory = c.id)}
                  ondisarm={() => (deletingCategory = null)}
                  onconfirm={() => deleteCategory(c.id)}
                />
              {/if}
            </div>
            {#if deletingCategory === c.id}
              <ConfirmText><p>{t("categories.deleteConfirm")}</p></ConfirmText>
            {/if}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  <form class="add" onsubmit={addCategory}>
    <IconPicker bind:value={newIcon} fallback="" compact />
    <input class="grow" bind:value={newCategory} placeholder={t("sidebar.menu.newCategory")} maxlength="100" required />
    <button class="btn" type="submit">{t("common.add")}</button>
  </form>
</section>
{/if}

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  section + section {
    margin-top: 32px;
  }
  .new {
    display: none;
  }
  h2 {
    margin: 0;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .hint-text {
    margin: 0;
  }
  /* A card of rows. */
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-raised);
    overflow: hidden;
  }
  .list > li + li {
    border-top: 1px solid var(--border);
  }
  .item {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 56px;
    padding: 8px 12px 8px 16px;
  }
  .icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    color: inherit;
  }
  .main:hover {
    text-decoration: none;
  }
  .main:hover .label {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .name {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-strong);
    font-weight: 550;
  }
  .slug {
    flex: none;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .meta {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .buttons {
    flex: none;
    display: flex;
    gap: 6px;
  }
  .go {
    display: none;
    flex: none;
    color: var(--text-muted);
  }
  .confirm {
    padding: 0 16px 12px;
  }
  .grow {
    flex: 1;
    min-width: 10rem;
  }
  .add {
    display: flex;
    gap: 8px;
  }
  .cat-icon {
    margin-right: 6px;
  }
  .list form.item {
    flex-wrap: wrap;
  }
  /* Phone: a row opens the channel's form; deleting is in there. */
  @media (max-width: 760px) {
    .new {
      display: inline-flex;
      height: 44px;
    }
    .channels .buttons {
      display: none;
    }
    .channels .go {
      display: grid;
    }
    .item {
      min-height: 60px;
      padding: 8px 12px;
    }
  }
</style>
