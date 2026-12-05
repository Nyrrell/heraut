<script lang="ts">
  // Per-device notification mode of each channel. This device's settings
  // are in the live state; another device's are loaded when chosen.
  import IconGlyph from "../components/IconGlyph.svelte";
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { channelColor } from "../lib/format";
  import { deviceKindLabel, modeHint, modeLabel, MODES, sortByPosition } from "../lib/settings";
  import { t } from "../lib/i18n.svelte";
  import type { DeviceInfo, Mode } from "../lib/types";
  import { inApp } from "../lib/native";
  import AppCard from "./AppCard.svelte";
  import PushCard from "./PushCard.svelte";

  let devices = $state<DeviceInfo[]>([]);
  // svelte-ignore state_referenced_locally
  let deviceId = $state(app.state.device?.id ?? 0);
  let other = $state<Record<string, Mode> | null>(null);
  let error = $state<string | null>(null);
  let saving = $state<number | null>(null);

  const isCurrent = $derived(deviceId === app.state.device?.id);
  const settings = $derived(isCurrent ? app.state.settings : other);
  const channels = $derived(sortByPosition(app.state.channels));
  const modes = MODES;

  onMount(async () => {
    try {
      devices = (await api.devices()).devices.filter((d) => !d.revoked_at);
    } catch (e) {
      error = app.failed(e);
    }
  });

  async function choose(id: number) {
    deviceId = id;
    other = null;
    error = null;
    if (id === app.state.device?.id) return;
    try {
      other = await api.channelSettings(id);
    } catch (e) {
      error = app.failed(e);
    }
  }

  async function set(channelId: number, value: string) {
    saving = channelId;
    error = null;
    try {
      // "" = the channel's default.
      const res = await api.setChannelSettings(deviceId, { [channelId]: value === "" ? null : (value as Mode) });
      if (!isCurrent) other = res; // this device: the settings.updated event does it
    } catch (e) {
      error = app.failed(e);
    }
    saving = null;
  }
</script>

{#if inApp}
  <AppCard />
{:else}
  <PushCard />
{/if}

<section>
  <h2 class="settings-h2">{t("notifications.title")}</h2>
  <p class="hint-text">{t("notifications.hint")}</p>

  {#if devices.length > 1}
    <div class="device">
      <label class="sub" for="notif-device">{t("notifications.device")}</label>
      <select id="notif-device" value={String(deviceId)} onchange={(e) => choose(Number(e.currentTarget.value))}>
        {#each devices as d (d.id)}
          <option value={String(d.id)}>{d.name} ({deviceKindLabel(d.kind)}){d.current ? t("notifications.thisDevice") : ""}</option>
        {/each}
      </select>
    </div>
  {/if}

  {#if error}<p class="form-error" role="alert">{error}</p>{/if}

  {#if channels.length === 0}
    <p class="hint-text">{t("notifications.noChannel")}</p>
  {:else if settings === null}
    <p class="hint-text">{t("common.loading")}</p>
  {:else}
    <ul class="list-card" aria-label={t(isCurrent ? "notifications.setting.this" : "notifications.setting.chosen")}>
      {#each channels as ch (ch.id)}
        {@const own = settings[String(ch.id)]}
        <li class="row">
          <span class="icon" style:color={channelColor(ch.color)}><IconGlyph icon={ch.icon} fallback="#" /></span>
          <span class="name">{ch.name}</span>
          <select
            value={own ?? ""}
            disabled={saving === ch.id}
            aria-label={t("notifications.of", { name: ch.name })}
            onchange={(e) => set(ch.id, e.currentTarget.value)}
          >
            <option value="">{t("notifications.default", { mode: modeLabel(ch.default_mode) })}</option>
            {#each modes as m (m)}<option value={m}>{modeLabel(m)}</option>{/each}
          </select>
        </li>
      {/each}
    </ul>
  {/if}
  <p class="legend">
    {#each modes as m, i (m)}{#if i > 0}{" · "}{/if}<strong>{modeLabel(m)}</strong>{t("notifications.legendSep")}{modeHint(m)}{/each}
  </p>
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-top: 32px;
  }
  .hint-text {
    margin: 0;
  }
  .device {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 12px;
  }
  .device select {
    flex: 1;
    min-width: 0;
    max-width: 26rem;
  }
  .sub {
    font-size: 0.8125rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    padding: 8px 12px 8px 16px;
  }
  .icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-strong);
    font-weight: 550;
  }
  .row select {
    flex: none;
    width: 14rem;
    max-width: 55%;
  }
  .legend {
    margin: 0;
    font-size: 0.75rem;
    line-height: 1.125rem;
    color: var(--text-muted);
    text-wrap: pretty;
  }
  .legend strong {
    color: var(--text);
    font-weight: 550;
  }
</style>
