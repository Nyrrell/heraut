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
  import { cssColor } from "../lib/format";
  import { channelFields, emptyChannel, modeLabel, retentionLabel, sortByPosition } from "../lib/settings";
  import type { ChannelFields, ChannelState } from "../lib/types";
  import ChannelForm from "./ChannelForm.svelte";
  import { t } from "../lib/i18n.svelte";

  const categories = $derived(sortByPosition(app.state.categories));
  const channels = $derived(sortByPosition(app.state.channels));
  const categoryName = (id: number | null) => categories.find((c) => c.id === id)?.name ?? t("channels.noCategory");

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
</script>

<section>
  <div class="title-row">
    <h2>{t("sidebar.channels")}</h2>
    {#if editing !== "new"}
      <button class="btn primary" onclick={() => (editing = "new")}>{t("sidebar.menu.newChannel")}</button>
    {/if}
  </div>

  {#if editing === "new"}
    <ChannelForm
      initial={emptyChannel(next)}
      {categories}
      creating
      save={createChannel}
      cancel={() => (editing = null)}
    />
  {/if}
  {#if channelError}<p class="form-error" role="alert">{channelError}</p>{/if}

  {#if channels.length === 0}
    <p class="hint-text">{t("channels.none")}</p>
  {/if}
  <ul class="list">
    {#each channels as ch (ch.id)}
      <li>
        <div class="item">
          <span class="icon" style:color={cssColor(ch.color, "var(--text-faint)")}><IconGlyph icon={ch.icon} fallback="#" /></span>
          <div class="main">
            <div class="name">
              {ch.name} <span class="mono slug">{ch.slug}</span>
              {#if ch.managed}<span
                  class="tag"
                  title={t("channels.fromFile")}
                  >{t("channels.fileTag")}</span
                >{/if}
            </div>
            <div class="meta">
              {categoryName(ch.category_id)} · {modeLabel(ch.default_mode)} · {t("channels.retention", { retention: retentionLabel(ch.retention_days, ch.retention_count) })}
            </div>
          </div>
          <div class="actions-row">
            <button class="btn small" onclick={() => (editing = editing === ch.id ? null : ch.id)}>{t("common.edit")}</button>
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
          {#if deleting === ch.id}
            <ConfirmText><p>{t("channels.deleteConfirm")}</p></ConfirmText>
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
  <form class="item add" onsubmit={addCategory}>
    <IconPicker bind:value={newIcon} fallback="" compact />
    <input class="grow" bind:value={newCategory} placeholder={t("sidebar.menu.newCategory")} maxlength="100" required />
    <button class="btn" type="submit">{t("common.add")}</button>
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
  .cat-icon {
    margin-right: 0.4rem;
  }
</style>
