<script lang="ts">
  // Per-device notification mode of each channel. This device's settings
  // are in the live state; another device's are loaded when chosen.
  import IconGlyph from "../components/IconGlyph.svelte";
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { cssColor } from "../lib/format";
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
  <h2>{t("notifications.title")}</h2>
  <p class="hint-text">{t("notifications.hint")}</p>
  <ul class="legend">
    {#each modes as m (m)}<li><strong>{modeLabel(m)}</strong>{t("notifications.legendSep")}{modeHint(m)}</li>{/each}
  </ul>

  {#if devices.length > 1}
    <label class="field device">
      <span>{t("notifications.device")}</span>
      <select value={String(deviceId)} onchange={(e) => choose(Number(e.currentTarget.value))}>
        {#each devices as d (d.id)}
          <option value={String(d.id)}>{d.name} ({deviceKindLabel(d.kind)}){d.current ? t("notifications.thisDevice") : ""}</option>
        {/each}
      </select>
    </label>
  {/if}

  {#if error}<p class="form-error" role="alert">{error}</p>{/if}

  {#if channels.length === 0}
    <p class="hint-text">{t("notifications.noChannel")}</p>
  {:else if settings === null}
    <p class="hint-text">{t("common.loading")}</p>
  {:else}
    <table>
      <thead>
        <tr><th>{t("notifications.channel")}</th><th>{t(isCurrent ? "notifications.setting.this" : "notifications.setting.chosen")}</th></tr>
      </thead>
      <tbody>
        {#each channels as ch (ch.id)}
          {@const own = settings[String(ch.id)]}
          <tr>
            <td>
              <span class="icon" style:color={cssColor(ch.color, "var(--text-faint)")}><IconGlyph icon={ch.icon} fallback="#" /></span>
              {ch.name}
            </td>
            <td>
              <select
                value={own ?? ""}
                disabled={saving === ch.id}
                aria-label={t("notifications.of", { name: ch.name })}
                onchange={(e) => set(ch.id, e.currentTarget.value)}
              >
                <option value="">{t("notifications.default", { mode: modeLabel(ch.default_mode) })}</option>
                {#each modes as m (m)}<option value={m}>{modeLabel(m)}</option>{/each}
              </select>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</section>

<style>
  h2 {
    margin: 0 0 0.5rem;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .hint-text {
    margin: 0 0 0.5rem;
  }
  .legend {
    margin: 0 0 1rem;
    padding-left: 1.25rem;
    font-size: 0.85rem;
    color: var(--text-muted);
  }
  .device {
    max-width: 24rem;
    margin-bottom: 1rem;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th {
    text-align: left;
    font-size: 0.75rem;
    font-weight: 700;
    text-transform: uppercase;
    color: var(--text-muted);
    padding: 0.4rem 0;
  }
  td {
    padding: 0.4rem 0.5rem 0.4rem 0;
    border-top: 1px solid var(--border);
  }
  td:last-child {
    width: 14rem;
  }
  td select {
    width: 100%;
  }
  .icon {
    display: inline-block;
    width: 1.25rem;
    text-align: center;
    font-weight: 700;
  }
</style>
