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

  let tokens = $state<Token[] | null>(null);
  let loadError = $state<string | null>(null);
  let editing = $state<"new" | number | null>(null);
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
      editing = null;
      await load();
      return null;
    } catch (e) {
      return app.failed(e);
    }
  }

  async function update(id: number, f: TokenFields): Promise<string | null> {
    try {
      await api.updateToken(id, f);
      editing = null;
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

<section>
  <div class="title-row">
    <h2>{t("tokens.title")}</h2>
    {#if editing !== "new" && app.state.channels.length > 0}
      <button class="btn primary" onclick={() => ((editing = "new"), (created = null))}>{t("tokens.new")}</button>
    {/if}
  </div>
  <p class="hint-text">
    {t("tokens.hint")}
  </p>

  {#if created}
    <SecretBox
      title={created.title}
      items={created.items}
      note={t("tokens.copyNow")}
      close={() => (created = null)}
    />
  {/if}

  {#if editing === "new"}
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
      cancel={() => (editing = null)}
    />
  {/if}
  {#if app.state.channels.length === 0}
    <p class="hint-text">{t("tokens.needChannel")}</p>
  {/if}

  {#if loadError}<p class="form-error" role="alert">{loadError}</p>{/if}
  {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}

  {#if tokens === null && !loadError}
    <p class="hint-text">{t("common.loading")}</p>
  {:else if tokens !== null && tokens.length === 0}
    <p class="hint-text">{t("tokens.none")}</p>
  {/if}

  <ul class="list">
    {#each active as tk (tk.id)}
      <li>
        <div class="item">
          <div class="main">
            <div class="name">
              {tk.name} <span class="tag">{kindLabel(tk.kind)}</span>
              {#if tk.kind === "gotify"}<span class="tag bad" title={t("tokens.gotify.title")}>{t("tokens.gotify.tag")}</span>{/if}
              {#if tk.managed}<span class="tag" title={t("tokens.fromFile")}>{t("channels.fileTag")}</span>{/if}
              <span class="mono prefix" title={t("tokens.prefix")}>{tk.prefix}…</span>
            </div>
            <div class="meta">
              → {channelName(tk.default_channel_id)} · {t("tokens.allowed", { channels: allowedLabel(tk) })} · {tk.rate_per_min}/min
            </div>
            <div class="meta">
              {#if tk.last_used_at}
                {t("tokens.used")} <time title={fullDate(tk.last_used_at)}>{shortDate(tk.last_used_at)}</time>
              {:else}
                {t("tokens.neverUsed")}
              {/if}
              · {t("tokens.createdOn")} <time title={fullDate(tk.created_at)}>{shortDate(tk.created_at)}</time>
            </div>
          </div>
          <div class="actions-row">
            {#if !tk.managed}
              <button class="btn small" onclick={() => (editing = editing === tk.id ? null : tk.id)}>{t("common.edit")}</button>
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
          </div>
          {#if armed(tk.id, "regenerate")}
            <ConfirmText warn bind:el={keepEl}>
              <p>
                {t("tokens.regenerate.confirm")}
              </p>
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
        </div>
        {#if editing === tk.id}
          <TokenForm
            initial={formFields(tk)}
            channels={app.state.channels}
            save={(f) => update(tk.id, f)}
            cancel={() => (editing = null)}
          />
        {/if}
      </li>
    {/each}
  </ul>

  {#if revoked.length > 0}
    <button class="btn ghost small toggle" onclick={() => (showRevoked = !showRevoked)}>
      <span class="chevron" class:folded={!showRevoked}><Icon name="chevron" size={14} /></span>
      {t("tokens.revoked", { count: revoked.length })}
    </button>
    {#if showRevoked}
      <p class="hint-text">
        {t("tokens.revoked.hint")}
      </p>
      <ul class="list">
        {#each revoked as tk (tk.id)}
          <li>
            <div class="item revoked">
              <div class="main">
                <div class="name">
                  {tk.name} <span class="tag">{kindLabel(tk.kind)}</span> <span class="tag bad">{t("tokens.revokedTag")}</span>
                  {#if tk.managed}<span class="tag" title={t("tokens.fromFile.short")}>{t("channels.fileTag")}</span>{/if}
                </div>
                <div class="meta">
                  → {channelName(tk.default_channel_id)} · {t("tokens.revokedTag")}
                  <time title={fullDate(tk.revoked_at!)}>{shortDate(tk.revoked_at!)}</time>
                </div>
                {#if tk.managed}
                  <div class="meta">{t("tokens.revoked.fromFile")}</div>
                {/if}
              </div>
              <div class="actions-row">
                <!-- A token declared in a file is deleted through the file. -->
                {#if !tk.managed}
                  <ConfirmButton
                    label={t("common.delete")}
                    armed={armed(tk.id, "delete")}
                    onarm={() => (confirming = { id: tk.id, action: "delete" })}
                    ondisarm={() => (confirming = null)}
                    onconfirm={() => run(tk.id, "delete")}
                  />
                {/if}
              </div>
              {#if armed(tk.id, "delete")}
                <ConfirmText><p>{t("tokens.delete.confirm")}</p></ConfirmText>
              {/if}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

<style>
  .title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 0.5rem;
  }
  h2 {
    margin: 0;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .hint-text {
    margin: 0 0 1rem;
  }
  .list {
    list-style: none;
    margin: 0.5rem 0 1rem;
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
  .item.revoked {
    opacity: 0.75;
  }
  .main {
    flex: 1;
    min-width: 14rem;
  }
  .name {
    color: var(--text-strong);
    font-weight: 500;
  }
  .prefix {
    color: var(--text-faint);
  }
  .meta {
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .toggle {
    margin-top: 0.5rem;
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .chevron {
    display: inline-flex;
    transition: transform 150ms ease-out;
  }
  .chevron.folded {
    transform: rotate(-90deg);
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
