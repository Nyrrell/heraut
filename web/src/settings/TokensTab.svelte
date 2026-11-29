<script lang="ts">
  // Ingest tokens. They are not in the live state (no events): the list
  // is loaded here and reloaded after each change.
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { fullDate, shortDate } from "../lib/format";
  import { KIND_LABELS, tokenUsage, type Usage } from "../lib/settings";
  import type { Token, TokenFields } from "../lib/types";
  import SecretBox from "./SecretBox.svelte";
  import TokenForm from "./TokenForm.svelte";
  import Icon from "../components/Icon.svelte";

  let tokens = $state<Token[] | null>(null);
  let loadError = $state<string | null>(null);
  let editing = $state<"new" | number | null>(null);
  let confirming = $state<{ id: number; action: "revoke" | "delete" | "regenerate" } | null>(null);
  // Regenerating a discord token: also make it a heraut one (an old gotify
  // token always becomes one).
  let toNative = $state(true);
  let actionError = $state<string | null>(null);
  let created = $state<{ title: string; items: Usage[] } | null>(null);
  let showRevoked = $state(false);

  const channelName = (id: number) => app.state.channels.find((c) => c.id === id)?.name ?? `#${id}`;
  const active = $derived((tokens ?? []).filter((t) => !t.revoked_at));
  const revoked = $derived((tokens ?? []).filter((t) => t.revoked_at));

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
        title: `Token « ${res.token.name} » créé`,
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

  async function regenerate(t: Token) {
    actionError = null;
    try {
      const res = await api.regenerateToken(t.id, t.kind !== "native" && toNative);
      created = {
        title: `Nouveau secret pour « ${res.token.name} »`,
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

  function allowedLabel(t: Token): string {
    if (t.allow_all) return "tous les salons";
    if (t.allowed_channels.length === 0) return "aucun autre salon";
    return t.allowed_channels.map(channelName).join(", ");
  }

  function formFields(t: Token): TokenFields {
    return {
      name: t.name,
      default_channel_id: t.default_channel_id,
      allow_all: t.allow_all,
      allowed_channels: t.allowed_channels,
      rate_per_min: t.rate_per_min,
      default_sender: t.default_sender,
      default_avatar: t.default_avatar,
      default_priority: t.default_priority,
      default_tone: t.default_tone,
    };
  }
</script>

<section>
  <div class="title-row">
    <h2>Tokens d'envoi</h2>
    {#if editing !== "new" && app.state.channels.length > 0}
      <button class="btn primary" onclick={() => ((editing = "new"), (created = null))}>Nouveau token</button>
    {/if}
  </div>
  <p class="hint-text">
    Un token permet à un script d'envoyer des messages. Son secret n'est affiché qu'à la création ou quand tu le
    régénères ; Héraut n'en garde qu'une empreinte.
  </p>

  {#if created}
    <SecretBox
      title={created.title}
      items={created.items}
      note="Copie-le maintenant : il ne sera plus jamais affiché. S'il est perdu, régénère-le."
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
    <p class="hint-text">Crée d'abord un salon : chaque token a un salon par défaut.</p>
  {/if}

  {#if loadError}<p class="form-error" role="alert">{loadError}</p>{/if}
  {#if actionError}<p class="form-error" role="alert">{actionError}</p>{/if}

  {#if tokens === null && !loadError}
    <p class="hint-text">Chargement…</p>
  {:else if tokens !== null && tokens.length === 0}
    <p class="hint-text">Aucun token.</p>
  {/if}

  <ul class="list">
    {#each active as t (t.id)}
      <li>
        <div class="item">
          <div class="main">
            <div class="name">
              {t.name} <span class="tag">{KIND_LABELS[t.kind]}</span>
              {#if t.kind === "gotify"}<span class="tag bad" title="L'API Gotify n'existe plus : régénère-le en token Héraut">refusé</span>{/if}
              {#if t.managed}<span class="tag" title="Déclaré dans un fichier appliqué avec « heraut admin apply » : se modifie dans ce fichier">fichier</span>{/if}
              <span class="mono prefix" title="Début du secret">{t.prefix}…</span>
            </div>
            <div class="meta">
              → {channelName(t.default_channel_id)} · autorisés : {allowedLabel(t)} · {t.rate_per_min}/min
            </div>
            <div class="meta">
              {#if t.last_used_at}
                utilisé <time title={fullDate(t.last_used_at)}>{shortDate(t.last_used_at)}</time>
              {:else}
                jamais utilisé
              {/if}
              · créé <time title={fullDate(t.created_at)}>{shortDate(t.created_at)}</time>
            </div>
          </div>
          <div class="actions-row">
            {#if confirming?.id === t.id && confirming.action === "regenerate"}
              <button class="btn danger small" onclick={() => regenerate(t)}>Régénérer</button>
              <button class="btn ghost small" onclick={() => (confirming = null)}>Annuler</button>
            {:else if confirming?.id === t.id}
              <button class="btn danger small" onclick={() => run(t.id, "revoke")}>Révoquer</button>
              <button class="btn ghost small" onclick={() => (confirming = null)}>Annuler</button>
            {:else if t.managed}
              <!-- declared in a file: only revoking is left here (a leaked secret) -->
              <button class="btn ghost small" onclick={() => (confirming = { id: t.id, action: "revoke" })}>
                Révoquer
              </button>
            {:else}
              <button class="btn small" onclick={() => (editing = editing === t.id ? null : t.id)}>Modifier</button>
              <button
                class="btn ghost small"
                onclick={() => ((confirming = { id: t.id, action: "regenerate" }), (toNative = true))}
              >
                Régénérer
              </button>
              <button class="btn ghost small" onclick={() => (confirming = { id: t.id, action: "revoke" })}>
                Révoquer
              </button>
            {/if}
          </div>
          <!-- Below, on its own line: the buttons above stay where they were. -->
          {#if confirming?.id === t.id && confirming.action === "regenerate"}
            <div class="confirm-text">
              <p class="confirm">
                Un nouveau secret remplace l'ancien, refusé immédiatement. Le salon, les réglages et les messages ne
                changent pas.
              </p>
              {#if t.kind === "gotify"}
                <p class="confirm">Il devient un token Héraut : l'API Gotify n'existe plus.</p>
              {:else if t.kind !== "native"}
                <label class="check">
                  <input type="checkbox" bind:checked={toNative} />
                  En faire un token Héraut (API complète ; l'API {KIND_LABELS[t.kind]} ne l'acceptera plus)
                </label>
              {/if}
            </div>
          {:else if confirming?.id === t.id}
            <div class="confirm-text">
              <p class="confirm">
                Le révoquer ? Les scripts qui l'utilisent seront refusés immédiatement.
                {#if t.managed}Il le restera jusqu'à ce que le fichier lui donne un nouveau secret.{/if}
              </p>
            </div>
          {/if}
        </div>
        {#if editing === t.id}
          <TokenForm
            initial={formFields(t)}
            channels={app.state.channels}
            save={(f) => update(t.id, f)}
            cancel={() => (editing = null)}
          />
        {/if}
      </li>
    {/each}
  </ul>

  {#if revoked.length > 0}
    <button class="btn ghost small toggle" onclick={() => (showRevoked = !showRevoked)}>
      <span class="chevron" class:folded={!showRevoked}><Icon name="chevron" size={14} /></span>
      Tokens révoqués ({revoked.length})
    </button>
    {#if showRevoked}
      <p class="hint-text">
        Un token révoqué garde son salon par défaut : supprime-le pour pouvoir supprimer ce salon.
      </p>
      <ul class="list">
        {#each revoked as t (t.id)}
          <li>
            <div class="item revoked">
              <div class="main">
                <div class="name">
                  {t.name} <span class="tag">{KIND_LABELS[t.kind]}</span> <span class="tag bad">révoqué</span>
                  {#if t.managed}<span class="tag" title="Déclaré dans un fichier appliqué avec « heraut admin apply »">fichier</span>{/if}
                </div>
                <div class="meta">
                  → {channelName(t.default_channel_id)} · révoqué
                  <time title={fullDate(t.revoked_at!)}>{shortDate(t.revoked_at!)}</time>
                </div>
                {#if t.managed}
                  <div class="meta">Un nouveau secret dans le fichier le réactive ; il se supprime en le retirant du fichier.</div>
                {/if}
              </div>
              <div class="actions-row">
                {#if t.managed}
                  <!-- declared in a file: deleted through the file -->
                {:else if confirming?.id === t.id}
                  <button class="btn danger small" onclick={() => run(t.id, "delete")}>Supprimer définitivement</button>
                  <button class="btn ghost small" onclick={() => (confirming = null)}>Annuler</button>
                {:else}
                  <button class="btn ghost small" onclick={() => (confirming = { id: t.id, action: "delete" })}>
                    Supprimer
                  </button>
                {/if}
              </div>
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
  .confirm {
    font-size: 0.85rem;
    color: var(--danger);
  }
  .confirm-text {
    flex-basis: 100%;
  }
  .confirm-text p {
    margin: 0;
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
