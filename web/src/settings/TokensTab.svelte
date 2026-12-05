<script lang="ts">
  // Ingest tokens. They are not in the live state (no events): the list
  // is loaded here and reloaded after each change.
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { fullDate, shortDate } from "../lib/format";
  import { kindLabel, tokenUsage, type Usage } from "../lib/settings";
  import type { Token, TokenFields } from "../lib/types";
  import SecretBox from "./SecretBox.svelte";
  import TokenForm from "./TokenForm.svelte";
  import Icon from "../components/Icon.svelte";
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  import { t } from "../lib/i18n.svelte";
  import { itemPath, NEW_ITEM, settingsPath } from "../lib/router";
  import { itemTitle } from "../lib/itemtitle.svelte";

  let tokens = $state<Token[] | null>(null);
  let loadError = $state<string | null>(null);
  // The form open, by the address: a token's id, or NEW_ITEM.
  const item = $derived(app.route.settingsItem);
  const editing = $derived(item && item !== NEW_ITEM ? tokens?.find((tk) => String(tk.id) === item && !tk.revoked_at) : undefined);
  $effect(() => {
    itemTitle.token = editing?.name ?? "";
  });
  const toList = () => app.navigate(settingsPath("tokens"));
  function open(e: MouseEvent, key: string | number) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    created = null;
    app.navigate(itemPath("tokens", key));
  }
  let confirming = $state<{ id: number; action: "revoke" | "delete" | "regenerate" } | null>(null);
  // Regenerating a discord token: also make it a heraut one (an old gotify
  // token always becomes one).
  let toNative = $state(true);
  // The explanation of Régénérer: its checkbox does not disarm the button.
  let keepEl = $state<HTMLElement | null>(null);
  const armed = (id: number, action: "revoke" | "delete" | "regenerate") =>
    confirming?.id === id && confirming.action === action;
  let actionError = $state<string | null>(null);
  let created = $state<{ title: string; items: Usage[] } | null>(null);
  let showRevoked = $state(false);

  const channelName = (id: number) => app.state.channels.find((c) => c.id === id)?.name ?? `#${id}`;
  const active = $derived((tokens ?? []).filter((tok) => !tok.revoked_at));
  const revoked = $derived((tokens ?? []).filter((tok) => tok.revoked_at));

  async function load() {
    try {
      tokens = (await api.tokens()).tokens;
      loadError = null;
    } catch (e) {
      loadError = app.failed(e);
    }
  }
  onMount(load);

  async function create(f: TokenFields): Promise<string | null> {
    try {
      const res = await api.createToken(f);
      created = {
        title: t("tokens.created", { name: res.token.name }),
        items: tokenUsage(res.token.kind, location.origin, res.secret, res.token.webhook_id),
      };
      toList();
      await load();
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function update(id: number, f: TokenFields): Promise<string | null> {
    try {
      await api.updateToken(id, f);
      toList();
      await load();
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function regenerate(tok: Token) {
    actionError = null;
    try {
      const res = await api.regenerateToken(tok.id, tok.kind !== "native" && toNative);
      created = {
        title: t("tokens.newSecret", { name: res.token.name }),
        items: tokenUsage(res.token.kind, location.origin, res.secret, res.token.webhook_id),
      };
    } catch (e) {
      actionError = app.failed(e);
    }
    confirming = null;
    if (item) toList();
    await load();
  }

  async function run(id: number, action: "revoke" | "delete") {
    actionError = null;
    try {
      if (action === "revoke") await api.revokeToken(id);
      else await api.deleteToken(id);
    } catch (e) {
      actionError = app.failed(e);
    }
    confirming = null;
    if (item) toList();
    await load();
  }

  function allowedLabel(tok: Token): string {
    if (tok.allow_all) return t("tokens.allowed.all");
    if (tok.allowed_channels.length === 0) return t("tokens.allowed.none");
    return tok.allowed_channels.map(channelName).join(", ");
  }

  function formFields(tok: Token): TokenFields {
    return {
      name: tok.name,
      default_channel_id: tok.default_channel_id,
      allow_all: tok.allow_all,
      allowed_channels: tok.allowed_channels,
      rate_per_min: tok.rate_per_min,
      default_sender: tok.default_sender,
      default_avatar: tok.default_avatar,
      default_priority: tok.default_priority,
      default_tone: tok.default_tone,
    };
  }
</script>

{#snippet confirmButtons(tk: Token)}
  {#if !tk.managed}
    <ConfirmButton
      label={t("tokens.regenerate")}
      warn
      armed={armed(tk.id, "regenerate")}
      onarm={() => ((confirming = { id: tk.id, action: "regenerate" }), (toNative = true))}
      ondisarm={() => (confirming = null)}
      onconfirm={() => regenerate(tk)}
      keep={keepEl}
    />
  {/if}
  <!-- A token declared in a file can still be revoked here (a leaked secret). -->
  <ConfirmButton
    label={t("tokens.revoke")}
    armed={armed(tk.id, "revoke")}
    onarm={() => (confirming = { id: tk.id, action: "revoke" })}
    ondisarm={() => (confirming = null)}
    onconfirm={() => run(tk.id, "revoke")}
  />
{/snippet}

{#snippet confirmText(tk: Token)}
  {#if armed(tk.id, "regenerate")}
    <ConfirmText warn bind:el={keepEl}>
      <p>{t("tokens.regenerate.confirm")}</p>
      {#if tk.kind === "gotify"}
        <p>{t("tokens.regenerate.gotify")}</p>
      {:else if tk.kind !== "native"}
        <label class="check">
          <input type="checkbox" bind:checked={toNative} />
          {t("tokens.regenerate.toNative", { kind: kindLabel(tk.kind) })}
        </label>
      {/if}
    </ConfirmText>
  {:else if armed(tk.id, "revoke")}
    <ConfirmText>
      <p>
        {t("tokens.revoke.confirm")}
        {#if tk.managed}{t("tokens.revoke.fromFile")}{/if}
      </p>
    </ConfirmText>
  {/if}
{/snippet}

{#if item === NEW_ITEM}
  <div class="form-card">
    <TokenForm
      initial={{
        name: "",
        default_channel_id: app.current?.id ?? 0,
        allow_all: false,
        allowed_channels: [],
        rate_per_min: 60,
        default_sender: "",
        default_avatar: "",
        default_priority: "",
        default_tone: "",
      }}
      channels={app.state.channels}
      creating
      save={create}
      cancel={toList}
    />
  </div>
{:else if item}
  {#if tokens === null && !loadError}
    <p class="hint-text">{t("common.loading")}</p>
  {:else if editing}
    {@const tk = editing}
    {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}
    {#key tk.id}
      <div class="form-card">
        <TokenForm
          initial={formFields(tk)}
          channels={app.state.channels}
          readonly={tk.managed}
          save={(f) => update(tk.id, f)}
          cancel={toList}
        >
          {#snippet actions()}{@render confirmButtons(tk)}{/snippet}
          {#snippet below()}{@render confirmText(tk)}{/snippet}
        </TokenForm>
      </div>
    {/key}
  {:else}
    <p class="hint-text">{t("tokens.notFound")}</p>
  {/if}
{:else}
<section>
  <p class="hint-text">{t("tokens.hint")}</p>
  <!-- On a computer, "Nouveau token" is beside the page's title. -->
  {#if app.state.channels.length > 0}
    <a class="btn primary new" href={itemPath("tokens", NEW_ITEM)} onclick={(e) => open(e, NEW_ITEM)}>{t("tokens.new")}</a>
  {:else}
    <p class="hint-text">{t("tokens.needChannel")}</p>
  {/if}

  {#if created}
    <SecretBox title={created.title} items={created.items} note={t("tokens.copyNow")} close={() => (created = null)} />
  {/if}

  {#if loadError}<p class="form-error" role="alert">{loadError}</p>{/if}
  {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}

  {#if tokens === null && !loadError}
    <p class="hint-text">{t("common.loading")}</p>
  {:else if tokens !== null && tokens.length === 0}
    <p class="hint-text">{t("tokens.none")}</p>
  {/if}

  {#if active.length > 0}
    <ul class="list active">
      {#each active as tk (tk.id)}
        <li>
          <div class="item">
            <a class="main" href={itemPath("tokens", tk.id)} onclick={(e) => open(e, tk.id)} aria-label={t("tokenForm.edit", { name: tk.name })}>
              <span class="name">
                <span class="label">{tk.name}</span>
                <span class="mono prefix" title={t("tokens.prefix")}>{tk.prefix}…</span>
                {#if tk.kind !== "native"}<span class="tag">{kindLabel(tk.kind)}</span>{/if}
                {#if tk.kind === "gotify"}<span class="tag bad" title={t("tokens.gotify.title")}>{t("tokens.gotify.tag")}</span>{/if}
                {#if tk.managed}<span class="tag" title={t("tokens.fromFile")}>{t("channels.fileTag")}</span>{/if}
              </span>
              <span class="meta">
                {channelName(tk.default_channel_id)} · {t("tokens.allowed", { channels: allowedLabel(tk) })} · {#if tk.last_used_at}{t("tokens.used")}
                  <time title={fullDate(tk.last_used_at)}>{shortDate(tk.last_used_at)}</time>{:else}{t("tokens.neverUsed")}{/if}
              </span>
            </a>
            <span class="go"><Icon name="forward" size={18} /></span>
            <div class="buttons">
              {#if !tk.managed}
                <a class="btn small" href={itemPath("tokens", tk.id)} onclick={(e) => open(e, tk.id)}>{t("common.edit")}</a>
              {/if}
              {@render confirmButtons(tk)}
            </div>
          </div>
          {#if armed(tk.id, "regenerate") || armed(tk.id, "revoke")}
            <div class="confirm">{@render confirmText(tk)}</div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  {#if revoked.length > 0}
    <div class="revoked-block">
      <button class="toggle" aria-expanded={showRevoked} onclick={() => (showRevoked = !showRevoked)}>
        <span class="chevron" class:folded={!showRevoked}><Icon name="chevron" size={14} /></span>
        {t("tokens.revoked", { count: revoked.length })}
      </button>
      {#if showRevoked}
        <p class="hint-text revoked-hint">{t("tokens.revoked.hint")}</p>
        <ul class="list">
          {#each revoked as tk (tk.id)}
            <li>
              <div class="item revoked">
                <div class="main">
                  <span class="name">
                    <span class="label">{tk.name}</span>
                    {#if tk.kind !== "native"}<span class="tag">{kindLabel(tk.kind)}</span>{/if}
                    {#if tk.managed}<span class="tag" title={t("tokens.fromFile.short")}>{t("channels.fileTag")}</span>{/if}
                  </span>
                  <span class="meta">
                    {channelName(tk.default_channel_id)} · {t("tokens.revokedTag")}
                    <time title={fullDate(tk.revoked_at!)}>{shortDate(tk.revoked_at!)}</time>
                  </span>
                  {#if tk.managed}<span class="meta">{t("tokens.revoked.fromFile")}</span>{/if}
                </div>
                <!-- A token declared in a file is deleted through the file. -->
                {#if !tk.managed}
                  <div class="buttons always">
                    <ConfirmButton
                      label={t("common.delete")}
                      armed={armed(tk.id, "delete")}
                      onarm={() => (confirming = { id: tk.id, action: "delete" })}
                      ondisarm={() => (confirming = null)}
                      onconfirm={() => run(tk.id, "delete")}
                    />
                  </div>
                {/if}
              </div>
              {#if armed(tk.id, "delete")}
                <div class="confirm"><ConfirmText><p>{t("tokens.delete.confirm")}</p></ConfirmText></div>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
</section>
{/if}

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .hint-text {
    margin: 0;
  }
  .new {
    display: none;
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
  .item.revoked {
    opacity: 0.75;
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    color: inherit;
  }
  a.main:hover {
    text-decoration: none;
  }
  a.main:hover .label {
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
  .prefix {
    flex: none;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .tag {
    flex: none;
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
  .revoked-block {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-top: 12px;
  }
  .toggle {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    align-self: flex-start;
    min-height: 36px;
    padding: 0 10px 0 6px;
    border-radius: 8px;
    color: var(--text-muted);
    font-weight: 550;
  }
  .toggle:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .chevron {
    display: inline-flex;
    transition: transform var(--dur-mid) ease-out;
  }
  .chevron.folded {
    transform: rotate(-90deg);
  }
  @media (max-width: 760px) {
    .new {
      display: inline-flex;
      height: 44px;
    }
    /* A row opens the token's form: Régénérer and Révoquer are in there. */
    .active .buttons {
      display: none;
    }
    .active .go {
      display: grid;
    }
    .item {
      min-height: 60px;
      padding: 8px 12px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
