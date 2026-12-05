<script lang="ts">
  // In the Android app, notifications come from the app's own connection
  // (no Web Push). Its sounds and vibrations are Android's settings of the
  // app; the battery optimization must be off for them to come on time.
  import { onMount } from "svelte";
  import { appInfo, appSettings, bridge } from "../lib/native";
  import { t } from "../lib/i18n.svelte";
  import Icon from "../components/Icon.svelte";

  // Read again while shown: the user comes back from Android's settings.
  let info = $state(appInfo());
  onMount(() => {
    const timer = setInterval(() => (info = appInfo()), 1500);
    return () => clearInterval(timer);
  });
</script>

<!-- Built like the push notifications of a browser (PushCard). -->
<section class="app-card" class:on={!!info?.notifications_enabled && !!info?.battery_exempt}>
  <h2><span class="bell" aria-hidden="true"><Icon name="phone" size={18} /></span>{t("appCard.title")}</h2>
  <div class="body">
  <p class="hint-text">{t("appCard.hint")}</p>
  {#if appSettings}
    {#if info && !info.notifications_enabled}
      <p class="form-warn">{t("appCard.disabled")}</p>
    {/if}
    {#if info && !info.battery_exempt}
      <p class="form-warn">{t("appCard.battery")}</p>
    {/if}
    <div class="actions-row">
      <button class="btn" onclick={() => bridge?.openNotificationSettings?.()}>{t("appCard.sounds")}</button>
      {#if info && !info.battery_exempt}
        <button class="btn" onclick={() => bridge?.requestBatteryExemption?.()}>
          {t("appCard.battery.off")}
        </button>
      {/if}
    </div>
  {:else}
    <!-- An app older than v0.6.1: its own screen holds these settings. -->
    <div class="actions-row">
      <button class="btn" onclick={() => bridge?.openSettings()}>{t("appCard.old")}</button>
    </div>
  {/if}
  </div>
</section>

<style>
  /* The title above the card, its icon green when notifications come. */
  .app-card {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .bell {
    display: inline-flex;
    color: var(--text-muted);
  }
  .app-card.on .bell {
    color: var(--ok);
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-raised);
  }
  .body > p {
    margin: 0;
  }
  @media (max-width: 760px) {
    .body {
      padding: 14px 12px;
    }
  }
</style>
