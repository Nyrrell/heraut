<script lang="ts">
  // Push notifications of this browser: subscribe, pause, test, and the
  // payload mode (content in the push, or only a signal).
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import * as push from "../lib/push";
  import type { PayloadMode, Transport } from "../lib/types";

  let transports = $state<Transport[]>([]);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let info = $state<string | null>(null);

  const supported = push.supported();
  const dev = import.meta.env.DEV;
  const t = $derived(transports.find((x) => x.kind === "webpush"));
  const permission = $derived(supported ? Notification.permission : "denied");

  const REASONS: Record<string, string> = {
    gone: "l'abonnement a expiré côté navigateur",
    too_many_failures: "trop d'échecs d'envoi",
  };

  async function reload() {
    try {
      transports = (await api.transports()).transports;
    } catch (e) {
      error = app.failed(e);
    }
    loaded = true;
  }
  onMount(reload);

  async function act(fn: () => Promise<unknown>, done?: string) {
    busy = true;
    error = null;
    info = null;
    try {
      await fn();
      if (done) info = done;
    } catch (e) {
      error = e instanceof push.PushError ? e.message : app.failed(e);
    }
    await reload();
    busy = false;
  }

  const enable = (fresh = false) => act(() => push.enable(t?.payload_mode, fresh));
  const disable = () => act(() => push.disable(transports));
  const pause = (on: boolean) => act(() => api.updateTransport(t!.id, { enabled: on }));
  const test = () => act(() => api.testTransport(t!.id), "Notification de test envoyée.");
  const setMode = (mode: PayloadMode) => act(() => api.updateTransport(t!.id, { payload_mode: mode }));
</script>

<section class="panel push">
  <h2>Notifications push sur cet appareil</h2>
  {#if !supported}
    <p class="hint-text">
      Ce navigateur ne gère pas les notifications push. Sur iPhone, il faut d'abord installer l'application
      (« Sur l'écran d'accueil »).
    </p>
  {:else if dev}
    <p class="form-warn">
      Serveur de dev Vite : le service worker n'est pas actif. Pour tester le push, lance le binaire (<code
        >make build</code
      >) et ouvre son port directement.
    </p>
  {:else if !loaded}
    <p class="hint-text">Chargement…</p>
  {:else if permission === "denied"}
    <p class="hint-text">
      Les notifications sont bloquées pour ce site. Autorise-les dans les réglages du navigateur (icône à gauche de
      l'adresse), puis recharge la page.
    </p>
  {:else if !t}
    <p class="hint-text">Désactivées. Un message reçu pendant que l'application est fermée n'affichera rien.</p>
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={() => enable()}>Activer les notifications</button>
    </div>
  {:else if !t.enabled && t.disabled_reason === "user"}
    <p class="hint-text">En pause.</p>
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={() => pause(true)}>Reprendre</button>
      <button class="btn" disabled={busy} onclick={disable}>Désactiver</button>
    </div>
  {:else if !t.enabled}
    <p class="form-warn">
      Interrompues : {REASONS[t.disabled_reason ?? ""] ?? "erreur"}. Réactive-les pour créer un nouvel abonnement.
    </p>
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={() => enable(true)}>Réactiver</button>
      <button class="btn" disabled={busy} onclick={disable}>Désactiver</button>
    </div>
  {:else}
    <p class="hint-text">
      Activées.
      {#if t.last_ok_at}Dernier envoi réussi : {new Date(t.last_ok_at).toLocaleString("fr-FR")}.{/if}
      Pas de notification tant que l'application est affichée à l'écran.
    </p>
    <label class="field mode">
      <span>Contenu des notifications</span>
      <select
        value={t.payload_mode ?? "content"}
        disabled={busy}
        onchange={(e) => setMode(e.currentTarget.value as PayloadMode)}
      >
        <option value="content">Texte dans le push (chiffré, arrive même sans réseau ensuite)</option>
        <option value="signal">Signal seul (le téléphone va chercher le message)</option>
      </select>
    </label>
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={test}>Envoyer un test</button>
      <button class="btn" disabled={busy} onclick={() => pause(false)}>Mettre en pause</button>
      <button class="btn" disabled={busy} onclick={disable}>Désactiver</button>
    </div>
  {/if}
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  {#if info}<p class="hint-text" role="status">{info}</p>{/if}
</section>

<style>
  .push {
    margin-bottom: 1.5rem;
  }
  h2 {
    margin: 0 0 0.5rem;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .mode {
    max-width: 32rem;
    margin: 0.5rem 0;
  }
</style>
