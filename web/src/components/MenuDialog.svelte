<script lang="ts" module>
  import type { Category, ChannelState } from "../lib/types";
  // What the sidebar's menus open: the same forms as Settings → Channels.
  export type MenuDialogKind =
    | { kind: "channel-new"; category: number | null }
    | { kind: "channel-edit"; ch: ChannelState }
    | { kind: "channel-delete"; ch: ChannelState }
    | { kind: "category-new" }
    | { kind: "category-edit"; cat: Category }
    | { kind: "category-delete"; cat: Category };
</script>

<script lang="ts">
  import IconPicker from "./IconPicker.svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { nextPosition } from "../lib/model";
  import { channelFields, emptyChannel, sortByPosition } from "../lib/settings";
  import type { ChannelFields } from "../lib/types";
  import ChannelForm from "../settings/ChannelForm.svelte";
  import Modal from "./Modal.svelte";
  import { t, tParts } from "../lib/i18n.svelte";

  let { dialog, close }: { dialog: MenuDialogKind; close: () => void } = $props();

  const categories = $derived(sortByPosition(app.state.categories));
  const next = $derived(nextPosition(app.state));

  const title = $derived.by(() => {
    switch (dialog.kind) {
      case "channel-new":
        return t("sidebar.menu.newChannel");
      case "channel-edit":
        return t("dialog.edit", { name: dialog.ch.name });
      case "channel-delete":
        return t("sidebar.menu.deleteChannel");
      case "category-new":
        return t("sidebar.menu.newCategory");
      case "category-edit":
        return t("dialog.edit", { name: dialog.cat.name });
      case "category-delete":
        return t("sidebar.menu.deleteCategory");
    }
  });

  async function call(f: () => Promise<unknown>): Promise<string | null> {
    try {
      await f();
      close();
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  // The category form (name and icon).
  // svelte-ignore state_referenced_locally
  let catName = $state(dialog.kind === "category-edit" ? dialog.cat.name : "");
  // svelte-ignore state_referenced_locally
  let catIcon = $state(dialog.kind === "category-edit" ? (dialog.cat.icon ?? "") : "");
  let error = $state<string | null>(null);
  let busy = $state(false);

  async function saveCategory(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    const d = dialog;
    error = await call(() =>
      d.kind === "category-edit"
        ? api.updateCategory(d.cat.id, { name: catName, icon: catIcon.trim() })
        : api.createCategory(catName, catIcon.trim(), next),
    );
    busy = false;
  }

  async function remove() {
    busy = true;
    const d = dialog;
    if (d.kind === "channel-delete") {
      error = await call(() => api.deleteChannel(d.ch.id));
      if (!error && app.route.channel === d.ch.slug) app.go(null);
    } else if (d.kind === "category-delete") {
      error = await call(() => api.deleteCategory(d.cat.id));
    }
    busy = false;
  }

  function newChannel(category: number | null): ChannelFields {
    return { ...emptyChannel(next), category_id: category };
  }
  const count = (id: number) => app.state.channels.filter((c) => c.category_id === id).length;
</script>

<Modal {title} {close}>
  {#if dialog.kind === "channel-new"}
    <ChannelForm
      initial={newChannel(dialog.category)}
      {categories}
      creating
      save={(f) => call(() => api.createChannel(f))}
      cancel={close}
    />
  {:else if dialog.kind === "channel-edit"}
    {@const ch = dialog.ch}
    <ChannelForm
      initial={channelFields(ch)}
      {categories}
      managed={ch.managed}
      channelId={ch.id}
      save={(f) => call(() => api.updateChannel(ch.id, f))}
      cancel={close}
    />
  {:else if dialog.kind === "category-new" || dialog.kind === "category-edit"}
    {@const managed = dialog.kind === "category-edit" && dialog.cat.managed}
    <form class="cat-form" onsubmit={saveCategory}>
      <div class="row">
        <div class="icon-field">
          <span>{t("common.icon")}</span>
          <IconPicker bind:value={catIcon} fallback="" compact />
        </div>
        <label class="grow">
          <span>{t("common.name")}</span>
          <!-- svelte-ignore a11y_autofocus -->
          <input
            bind:value={catName}
            maxlength="100"
            required
            autofocus={!managed}
            disabled={managed}
            title={managed ? t("dialog.category.nameFromFile") : undefined}
          />
        </label>
      </div>
      {#if managed}
        <p class="hint-text">{t("dialog.category.fromFileHint")}</p>
      {/if}
      {#if error}<p class="form-error" role="alert">{error}</p>{/if}
      <div class="actions-row end">
        <button class="btn ghost" type="button" onclick={close}>{t("common.cancel")}</button>
        <button class="btn primary" type="submit" disabled={busy}>
          {dialog.kind === "category-new" ? t("common.create") : t("common.save")}
        </button>
      </div>
    </form>
  {:else}
    <p>
      {#if dialog.kind === "channel-delete"}
        {@const [before, after] = tParts("dialog.channel.deleteConfirm", "name")}
        {before}<strong>{dialog.ch.name}</strong>{after}
      {:else}
        {@const [before, after] = tParts("dialog.category.deleteConfirm", "name", { count: count(dialog.cat.id) })}
        {before}<strong>{dialog.cat.name}</strong>{after}
      {/if}
    </p>
    {#if error}<p class="form-error" role="alert">{error}</p>{/if}
    <div class="actions-row end">
      <button class="btn ghost" onclick={close}>{t("common.cancel")}</button>
      <button class="btn danger" onclick={remove} disabled={busy}>{t("common.delete")}</button>
    </div>
  {/if}
</Modal>

<style>
  /* The form of Settings, without its frame: the dialog is one. */
  :global(.modal-root .channel-form) {
    padding: 0;
    border: none;
    background: none;
  }
  .cat-form {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .row {
    display: flex;
    gap: 0.75rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    font-size: 0.8rem;
    font-weight: 600;
    color: var(--text-muted);
  }
  .icon-field {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    font-size: 0.8rem;
    font-weight: 600;
    color: var(--text-muted);
  }
  .grow {
    flex: 1;
  }
  .end {
    justify-content: flex-end;
  }
  p {
    margin: 0 0 0.75rem;
  }
</style>
