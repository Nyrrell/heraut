<script lang="ts">
  // In the Android app, notifications come from the app's own connection
  // (no Web Push). Its sounds and vibrations are Android's settings of the
  // app; the battery optimization must be off for them to come on time.
  import { onMount } from "svelte";
  import { appInfo, appSettings, bridge } from "../lib/native";

  // Read again while shown: the user comes back from Android's settings.
  let info = $state(appInfo());
  onMount(() => {
    const t = setInterval(() => (info = appInfo()), 1500);
    return () => clearInterval(t);
  });
</script>

<section class="app-card">
  <h2>Notifications de l'app</h2>
  <p class="hint-text">
    L'app Héraut affiche les notifications elle-même, par la connexion qu'elle garde ouverte avec le serveur, même
    téléphone en veille. Les réglages par salon ci-dessous s'appliquent à ce téléphone. Rien ne s'affiche tant que l'app
    est ouverte à l'écran.
  </p>
  {#if appSettings}
    {#if info && !info.notifications_enabled}
      <p class="form-warn">Les notifications d'Héraut sont désactivées dans Android : rien ne s'affichera.</p>
    {/if}
    {#if info && !info.battery_exempt}
      <p class="form-warn">
        L'optimisation de batterie est active : en veille, Android coupe la connexion et les notifications arrivent en
        retard.
      </p>
    {/if}
    <div class="actions-row">
      <button class="btn" onclick={() => bridge?.openNotificationSettings?.()}>Sons, vibrations et autorisation</button>
      {#if info && !info.battery_exempt}
        <button class="btn" onclick={() => bridge?.requestBatteryExemption?.()}>
          Désactiver l'optimisation de batterie
        </button>
      {/if}
    </div>
  {:else}
    <!-- An app older than v0.6.1: its own screen holds these settings. -->
    <div class="actions-row">
      <button class="btn" onclick={() => bridge?.openSettings()}>Connexion, batterie et sons</button>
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
