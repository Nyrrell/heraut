<script lang="ts">
  // In the Android app, notifications come from the app's own connection
  // (no Web Push). Its sounds and vibrations are Android's settings of the
  // app; the battery optimization must be off for them to come on time.
  import { onMount } from "svelte";
  import { appInfo, appSettings, bridge } from "../lib/native";
  import { t } from "../lib/i18n.svelte";

  // Read again while shown: the user comes back from Android's settings.
  let info = $state(appInfo());
  onMount(() => {
    const timer = setInterval(() => (info = appInfo()), 1500);
    return () => clearInterval(timer);
  });
</script>

<section class="app-card">
  <h2>{t("appCard.title")}</h2>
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
</section>

<style>
  .app-card {
    margin-bottom: 1.5rem;
  }
  h2 {
    margin: 0 0 0.5rem;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .form-warn {
    margin-bottom: 0.75rem;
  }
</style>
