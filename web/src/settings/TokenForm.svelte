<script lang="ts">
  // Create or edit an ingest token. The kind is chosen at creation only.
  import IconPicker from "../components/IconPicker.svelte";
  import { CREATABLE_KINDS, kindLabel, sortByPosition } from "../lib/settings";
  import { t, tParts } from "../lib/i18n.svelte";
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

  const kindHints: Partial<Record<TokenKind, string>> = $derived({
    native: t("tokenForm.kind.native.hint"),
    discord: t("tokenForm.kind.discord.hint"),
  });

  const allowedHint = $derived(tParts("tokenForm.allowed.hint", "params"));

  function toggle(id: number, on: boolean) {
    allowed = on ? [...allowed, id] : allowed.filter((x) => x !== id);
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const r = Number(rate);
    if (!name.trim()) {
      error = t("channelForm.error.name");
      return;
    }
    if (!defaultChannel) {
      error = t("tokenForm.error.channel");
      return;
    }
    if (!Number.isInteger(r) || r <= 0) {
      error = t("tokenForm.error.rate");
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
      <span>{t("common.name")}</span>
      <input bind:value={name} maxlength="100" placeholder="backup-nas" required />
      <small>{t("tokenForm.name.hint")}</small>
    </label>
    {#if creating}
      <label class="field">
        <span>{t("tokenForm.kind")}</span>
        <select bind:value={kind}>
          {#each CREATABLE_KINDS as k (k)}<option value={k}>{kindLabel(k)}</option>{/each}
        </select>
        <small>{kindHints[kind]}</small>
      </label>
    {/if}
    <label class="field">
      <span>{t("tokenForm.channel")}</span>
      <select bind:value={defaultChannel} required>
        <option value="" disabled>{t("tokenForm.choose")}</option>
        {#each sorted as ch (ch.id)}<option value={String(ch.id)}>{ch.name} ({ch.slug})</option>{/each}
      </select>
    </label>
    <label class="field">
      <span>{t("tokenForm.rate")}</span>
      <input type="number" min="1" step="1" bind:value={rate} />
      <small>{t("tokenForm.rate.hint")}</small>
    </label>
  </div>

  <fieldset class="field">
    <legend>{t("tokenForm.allowed")}</legend>
    <small>{allowedHint[0]}<span class="mono">?channel=</span>, <span class="mono">"channel"</span>{allowedHint[1]}</small>
    <label class="check"><input type="checkbox" bind:checked={allowAll} /> {t("search.allChannels")}</label>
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
    <legend>{t("tokenForm.defaults")}</legend>
    <small>
      {t("tokenForm.defaults.hint")}{#if kind === "discord"}
        {t("tokenForm.defaults.discord")}{/if}
    </small>
    <div class="grid">
      <label class="field">
        <span>{t("search.sender")}</span>
        <input bind:value={sender} maxlength="80" placeholder="Gatus" />
      </label>
      <div class="field">
        <span>{t("tokenForm.avatar")}</span>
        <span><IconPicker bind:value={avatar} fallback="" label={t("tokenForm.avatar")} avatar /></span>
      </div>
      <label class="field">
        <span>{t("search.priority")}</span>
        <select bind:value={priority}>
          <option value="">{t("tokenForm.priority.normal")}</option>
          <option value="silent">{t("tokenForm.priority.silent")}</option>
          <option value="urgent">{t("tokenForm.priority.urgent")}</option>
        </select>
      </label>
      <label class="field">
        <span>{t("search.tone")}</span>
        <select bind:value={tone}>
          <option value="">{t("channelForm.category.none")}</option>
          <option value="success">{t("tokenForm.tone.success")}</option>
          <option value="info">{t("tokenForm.tone.info")}</option>
          <option value="warning">{t("tokenForm.tone.warning")}</option>
          <option value="error">{t("tokenForm.tone.error")}</option>
        </select>
      </label>
    </div>
  </fieldset>

  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  <div class="actions-row">
    <button class="btn primary" type="submit" disabled={busy}>{creating ? t("tokenForm.create") : t("common.save")}</button>
    <button class="btn ghost" type="button" onclick={cancel}>{t("common.cancel")}</button>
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
