<script lang="ts">
  // Create or edit an ingest token. The kind is chosen at creation only.
  import { KIND_LABELS, sortByPosition } from "../lib/settings";
  import type { ChannelState, TokenFields, TokenKind } from "../lib/types";

  let {
    initial,
    channels,
    creating = false,
    save,
    cancel,
  }: {
    initial: TokenFields;
    channels: ChannelState[];
    creating?: boolean;
    save: (f: TokenFields) => Promise<string | null>;
    cancel: () => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  const start = { ...initial, allowed_channels: [...initial.allowed_channels] };
  let name = $state(start.name);
  let kind = $state<TokenKind>(start.kind ?? "native");
  let defaultChannel = $state(String(start.default_channel_id || ""));
  let allowAll = $state(start.allow_all);
  let allowed = $state<number[]>(start.allowed_channels);
  let rate = $state(String(start.rate_per_min));
  let sender = $state(start.default_sender);
  let avatar = $state(start.default_avatar);
  let priority = $state(start.default_priority);
  let tone = $state(start.default_tone);
  let error = $state<string | null>(null);
  let busy = $state(false);

  const sorted = $derived(sortByPosition(channels));

  const kindHints: Record<TokenKind, string> = {
    native: "API Héraut : POST /api/v1/messages avec un en-tête Authorization.",
    gotify: "Scripts Gotify existants : POST /message (X-Gotify-Key, ?token= ou Bearer).",
    discord: "Outils qui savent poster sur un webhook Discord (Uptime Kuma, Sonarr…).",
  };

  function toggle(id: number, on: boolean) {
    allowed = on ? [...allowed, id] : allowed.filter((x) => x !== id);
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const r = Number(rate);
    if (!name.trim()) {
      error = "Le nom est obligatoire.";
      return;
    }
    if (!defaultChannel) {
      error = "Choisis un salon par défaut.";
      return;
    }
    if (!Number.isInteger(r) || r <= 0) {
      error = "Le débit doit être un entier positif.";
      return;
    }
    const f: TokenFields = {
      name: name.trim(),
      default_channel_id: Number(defaultChannel),
      allow_all: allowAll,
      allowed_channels: allowAll ? [] : allowed.filter((id) => id !== Number(defaultChannel)),
      rate_per_min: r,
      default_sender: sender.trim(),
      default_avatar: avatar.trim(),
      default_priority: priority,
      default_tone: tone,
    };
    if (creating) f.kind = kind;
    busy = true;
    error = await save(f);
    busy = false;
  }
</script>

<form class="panel token-form" onsubmit={submit}>
  <div class="grid">
    <label class="field">
      <span>Nom</span>
      <input bind:value={name} maxlength="100" placeholder="backup-nas" required />
      <small>Pour s'y retrouver : le script ou la machine qui l'utilise.</small>
    </label>
    {#if creating}
      <label class="field">
        <span>Type</span>
        <select bind:value={kind}>
          {#each Object.entries(KIND_LABELS) as [k, label] (k)}<option value={k}>{label}</option>{/each}
        </select>
        <small>{kindHints[kind]}</small>
      </label>
    {/if}
    <label class="field">
      <span>Salon par défaut</span>
      <select bind:value={defaultChannel} required>
        <option value="" disabled>Choisir…</option>
        {#each sorted as ch (ch.id)}<option value={String(ch.id)}>{ch.name} ({ch.slug})</option>{/each}
      </select>
    </label>
    <label class="field">
      <span>Débit maximal</span>
      <input type="number" min="1" step="1" bind:value={rate} />
      <small>Messages par minute (rafale de 20 au plus).</small>
    </label>
  </div>

  <fieldset class="field">
    <legend>Autres salons autorisés</legend>
    <small>Le script peut alors choisir un autre salon (<span class="mono">?channel=</span>, <span class="mono">"channel"</span>).</small>
    <label class="check"><input type="checkbox" bind:checked={allowAll} /> Tous les salons</label>
    {#if !allowAll}
      <div class="channels">
        {#each sorted as ch (ch.id)}
          {#if String(ch.id) !== defaultChannel}
            <label class="check">
              <input
                type="checkbox"
                checked={allowed.includes(ch.id)}
                onchange={(e) => toggle(ch.id, e.currentTarget.checked)}
              />
              {ch.name}
            </label>
          {/if}
        {/each}
      </div>
    {/if}
  </fieldset>

  <fieldset class="field">
    <legend>Valeurs par défaut des messages</legend>
    <small>
      Appliquées quand le message ne les précise pas : un outil tiers a ainsi son identité sans paramètre dans
      l'URL.{#if kind === "discord"}
        Pour un webhook Discord, la couleur de l'embed passe avant la tonalité par défaut.{/if}
    </small>
    <div class="grid">
      <label class="field">
        <span>Expéditeur</span>
        <input bind:value={sender} maxlength="80" placeholder="Gatus" />
      </label>
      <label class="field">
        <span>Avatar</span>
        <input bind:value={avatar} placeholder="🩺, GS ou https://…" />
      </label>
      <label class="field">
        <span>Priorité</span>
        <select bind:value={priority}>
          <option value="">Normale</option>
          <option value="silent">Silencieuse</option>
          <option value="urgent">Urgente</option>
        </select>
      </label>
      <label class="field">
        <span>Tonalité</span>
        <select bind:value={tone}>
          <option value="">Aucune</option>
          <option value="success">Succès (vert)</option>
          <option value="info">Info (bleu)</option>
          <option value="warning">Avertissement (orange)</option>
          <option value="error">Erreur (rouge)</option>
        </select>
      </label>
    </div>
  </fieldset>

  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  <div class="actions-row">
    <button class="btn primary" type="submit" disabled={busy}>{creating ? "Créer le token" : "Enregistrer"}</button>
    <button class="btn ghost" type="button" onclick={cancel}>Annuler</button>
  </div>
</form>

<style>
  .token-form {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 0.75rem 1rem;
  }
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0;
    font-size: 0.75rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--text-muted);
  }
  .channels {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 0.25rem 1rem;
  }
</style>
