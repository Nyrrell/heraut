<script lang="ts">
  // Create or edit an ingest token. The kind is chosen at creation only.
  // A token declared in a file shows its settings read-only (readonly).
  import type { Snippet } from "svelte";
  import IconPicker from "../components/IconPicker.svelte";
  import Segmented from "../components/Segmented.svelte";
  import { CREATABLE_KINDS, kindLabel, sortByPosition } from "../lib/settings";
  import { t, tParts } from "../lib/i18n.svelte";
  import type { ChannelState, Priority, TokenFields, TokenKind } from "../lib/types";

  let {
    initial,
    channels,
    creating = false,
    readonly = false,
    save,
    cancel,
    actions,
    below,
  }: {
    initial: TokenFields;
    channels: ChannelState[];
    creating?: boolean;
    readonly?: boolean;
    save: (f: TokenFields) => Promise<string | null>;
    cancel: () => void;
    // Régénérer, Révoquer: at the end of the buttons; their explanation
    // under them.
    actions?: Snippet;
    below?: Snippet;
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
  // "" is the normal priority: a segmented choice needs a value of its own.
  let priority = $state<"normal" | "silent" | "urgent">((start.default_priority || "normal") as "normal" | "silent" | "urgent");
  let tone = $state(start.default_tone);
  let error = $state<string | null>(null);
  let busy = $state(false);

  const uid = Math.random().toString(36).slice(2, 8);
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
      default_priority: (priority === "normal" ? "" : priority) as Priority | "",
      default_tone: tone,
    };
    if (creating) f.kind = kind;
    busy = true;
    error = await save(f);
    busy = false;
  }
</script>

<form class="token-form form-rows" onsubmit={submit}>
  {#if readonly}<p class="form-warn">{t("tokenForm.fromFile")}</p>{/if}
  <fieldset disabled={readonly}>
    {#if creating}
      <div class="frow">
        <span class="flabel" id="kind-{uid}">{t("tokenForm.kind")}</span>
        <div class="fctl">
          <Segmented bind:value={kind} labelledby="kind-{uid}" options={CREATABLE_KINDS.map((k) => ({ value: k, label: kindLabel(k) }))} />
          <small>{kindHints[kind]}</small>
        </div>
      </div>
    {/if}
    <div class="frow">
      <label class="flabel" for="name-{uid}">{t("common.name")}</label>
      <div class="fctl">
        <input id="name-{uid}" bind:value={name} maxlength="100" placeholder="backup-nas" required aria-describedby="name-hint-{uid}" />
        <small id="name-hint-{uid}">{t("tokenForm.name.hint")}</small>
      </div>
    </div>
    <div class="frow">
      <label class="flabel" for="ch-{uid}">{t("tokenForm.channel")}</label>
      <div class="fctl">
        <select id="ch-{uid}" bind:value={defaultChannel} required>
          <option value="" disabled>{t("tokenForm.choose")}</option>
          {#each sorted as ch (ch.id)}<option value={String(ch.id)}>{ch.name} ({ch.slug})</option>{/each}
        </select>
      </div>
    </div>
    <div class="frow">
      <span class="flabel" id="allowed-{uid}">{t("tokenForm.allowed")}</span>
      <div class="fctl" role="group" aria-labelledby="allowed-{uid}">
        <div class="checks">
          <label class="check all"><input type="checkbox" bind:checked={allowAll} /> {t("search.allChannels")}</label>
          {#if !allowAll}
            {#each sorted as ch (ch.id)}
              {#if String(ch.id) !== defaultChannel}
                <label class="check">
                  <input type="checkbox" checked={allowed.includes(ch.id)} onchange={(e) => toggle(ch.id, e.currentTarget.checked)} />
                  {ch.name}
                </label>
              {/if}
            {/each}
          {/if}
        </div>
        <small>{allowedHint[0]}<span class="mono">?channel=</span>, <span class="mono">"channel"</span>{allowedHint[1]}</small>
      </div>
    </div>
    <div class="frow">
      <label class="flabel" for="rate-{uid}">{t("tokenForm.rate")}</label>
      <div class="fctl">
        <input id="rate-{uid}" class="rate" type="number" min="1" step="1" bind:value={rate} aria-describedby="rate-hint-{uid}" />
        <small id="rate-hint-{uid}">{t("tokenForm.rate.hint")}</small>
      </div>
    </div>
    <div class="frow">
      <span class="flabel">{t("tokenForm.defaults")}</span>
      <div class="fctl">
        <div class="defaults">
          <span class="sub">{t("tokenForm.avatar")}</span>
          <span><IconPicker bind:value={avatar} fallback="" label={t("tokenForm.avatar")} avatar /></span>
          <label class="sub" for="sender-{uid}">{t("search.sender")}</label>
          <input id="sender-{uid}" bind:value={sender} maxlength="80" placeholder="Gatus" />
          <label class="sub" for="tone-{uid}">{t("search.tone")}</label>
          <select id="tone-{uid}" bind:value={tone}>
            <option value="">{t("channelForm.category.none")}</option>
            <option value="success">{t("tokenForm.tone.success")}</option>
            <option value="info">{t("tokenForm.tone.info")}</option>
            <option value="warning">{t("tokenForm.tone.warning")}</option>
            <option value="error">{t("tokenForm.tone.error")}</option>
          </select>
          <span class="sub" id="prio-{uid}">{t("search.priority")}</span>
          <Segmented
            bind:value={priority}
            labelledby="prio-{uid}"
            options={[
              { value: "normal", label: t("tokenForm.priority.normal") },
              { value: "silent", label: t("tokenForm.priority.silent") },
              { value: "urgent", label: t("tokenForm.priority.urgent") },
            ]}
          />
        </div>
        <small>
          {t("tokenForm.defaults.hint")}{#if kind === "discord"}
            {" " + t("tokenForm.defaults.discord")}{/if}
        </small>
      </div>
    </div>
  </fieldset>

  {#if error}<p class="form-error" role="alert">{error}</p>{/if}

  <div class="frow">
    <span></span>
    <div class="buttons">
      {#if !readonly}
        <button class="btn primary" type="submit" disabled={busy}>{creating ? t("tokenForm.create") : t("common.save")}</button>
      {/if}
      <button class="btn ghost" type="button" onclick={cancel}>{readonly ? t("tokenForm.back") : t("common.cancel")}</button>
      {#if actions}<span class="end">{@render actions()}</span>{/if}
    </div>
  </div>
  {@render below?.()}
</form>

<style>
  .token-form {
    display: flex;
    flex-direction: column;
  }
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  .checks {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: 4px 16px;
    width: 100%;
  }
  .checks .check {
    min-height: 32px;
  }
  .check.all {
    grid-column: 1 / -1;
  }
  .rate {
    max-width: 8rem;
  }
  /* The defaults: a small grid of their own labels and fields. */
  .defaults {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 8px 12px;
    width: 100%;
    max-width: 480px;
  }
  .sub {
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .defaults input,
  .defaults select {
    width: 100%;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .end {
    display: flex;
    gap: 8px;
    margin-left: auto;
  }
</style>
