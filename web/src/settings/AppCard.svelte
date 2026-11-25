<script lang="ts">
  // In the Android app, notifications come from the app's own connection
  // (no Web Push): its screen holds the connection state and the sounds.
  import { bridge } from "../lib/native";
</script>

<section class="app-card">
  <h2>Notifications de l'app</h2>
  <p class="hint-text">
    L'app Héraut affiche les notifications elle-même, par la connexion qu'elle garde ouverte avec le serveur, même
    téléphone en veille. Les réglages par salon ci-dessous s'appliquent à ce téléphone. Rien ne s'affiche tant que l'app
    est ouverte à l'écran.
  </p>
  <div class="actions-row">
    <button class="btn" onclick={() => bridge?.openSettings()}>Connexion, batterie et sons</button>
  </div>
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
</style>
