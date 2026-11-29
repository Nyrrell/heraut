<script lang="ts">
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  // The Android app's own state and settings (app v0.6.1 and later): its
  // connection, versions, updates, and unpairing. Read from the app every
  // second while shown.
  import { onMount } from "svelte";
  import { app } from "../lib/app.svelte";
  import { appInfo, bridge, type AppInfo } from "../lib/native";

  let info = $state<AppInfo | null>(appInfo());
  let confirming = $state(false);
  onMount(() => {
    const t = setInterval(() => (info = appInfo()), 1000);
    return () => clearInterval(t);
  });

  const host = $derived(info?.server.replace(/^https?:\/\//, "") ?? "");

  const connection = $derived.by((): { text: string; tone: "ok" | "warn" | "bad" } => {
    switch (info?.connection) {
      case "connected":
        return { text: `Connecté à ${host}`, tone: "ok" };
      case "waiting":
        return { text: `Hors ligne${info.connection_detail ? ` (${info.connection_detail})` : ""}, nouvel essai bientôt`, tone: "bad" };
      case "revoked":
        return { text: "Appareil révoqué sur le serveur", tone: "bad" };
      case "stopped":
        return { text: "Connexion arrêtée", tone: "warn" };
      default:
        return { text: `Connexion à ${host}…`, tone: "warn" };
    }
  });

  const update = $derived.by((): string => {
    if (!info) return "";
    const latest = info.latest_version_name;
    switch (info.update) {
      case "checking":
        return "Recherche…";
      case "up_to_date":
        return "À jour.";
      case "installing":
        return `Version ${latest} en cours d'installation…`;
      case "needs_permission":
        return `Version ${latest} disponible : touche la notification pour autoriser Héraut à installer ses mises à jour (une seule fois).`;
      case "no_apk":
        return "Le serveur ne propose pas l'app.";
      case "error":
        return "La recherche a échoué (serveur injoignable ?).";
      default:
        return "Pas encore vérifiée.";
    }
  });
</script>

{#if !info}
  <p class="hint-text">Ces réglages ne sont disponibles que dans l'app Android.</p>
{:else}
  <section>
    <h2>Connexion</h2>
    <p class="status {connection.tone}"><span class="dot" aria-hidden="true"></span>{connection.text}</p>
    <dl>
      <dt>Appareil</dt>
      <dd>{info.device_name || "—"}</dd>
      <dt>Serveur</dt>
      <dd>{host}{app.serverVersion ? ` · ${app.serverVersion}` : ""}</dd>
    </dl>
  </section>

  <section>
    <h2>Version de l'app</h2>
    <dl>
      <dt>Installée</dt>
      <dd>{info.version_name} <span class="muted">(code {info.version_code})</span></dd>
      <dt>Mise à jour</dt>
      <dd>{update}</dd>
    </dl>
    <p class="hint-text">L'app se met à jour toute seule depuis le serveur, quand il en propose une nouvelle version.</p>
    <div class="actions-row">
      <button class="btn" disabled={info.update === "checking"} onclick={() => bridge?.checkUpdate?.()}>
        Rechercher une mise à jour
      </button>
      <button class="btn ghost" onclick={() => bridge?.openAppSettings?.()}>Réglages Android de l'app</button>
    </div>
  </section>

  <section>
    <h2>Ce téléphone</h2>
    <div class="actions-row">
      <ConfirmButton
        label="Déconnecter ce téléphone"
        small={false}
        armed={confirming}
        onarm={() => (confirming = true)}
        ondisarm={() => (confirming = false)}
        onconfirm={() => bridge?.unpair?.()}
      />
      {#if confirming}
        <ConfirmText>
          <p>
            Il ne recevra plus de notifications et sera révoqué sur le serveur ; pour le reconnecter, il faudra un
            nouveau code d'appairage.
          </p>
        </ConfirmText>
      {/if}
    </div>
  </section>
{/if}

<style>
  section + section {
    margin-top: 2rem;
  }
  h2 {
    margin: 0 0 0.75rem;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .status {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin: 0 0 0.75rem;
    font-weight: 600;
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    flex: none;
  }
  .status.ok .dot {
    background: var(--ok);
  }
  .status.warn .dot {
    background: var(--warn);
  }
  .status.bad .dot {
    background: var(--danger);
  }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.4rem 1rem;
    margin: 0 0 0.75rem;
  }
  dt {
    color: var(--text-muted);
  }
  dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .muted {
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .form-warn {
    margin-bottom: 0.75rem;
  }
</style>
