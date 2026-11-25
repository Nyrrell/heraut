<script lang="ts">
  // Devices: rename, revoke, and pair the Android apps (heraut's, Gotify's).
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { fullDate, shortDate } from "../lib/format";
  import { deviceKindLabel, type Usage } from "../lib/settings";
  import type { DeviceInfo } from "../lib/types";
  import SecretBox from "./SecretBox.svelte";

  let devices = $state<DeviceInfo[] | null>(null);
  let error = $state<string | null>(null);
  let renaming = $state<number | null>(null);
  let renameValue = $state("");
  let revoking = $state<number | null>(null);
  let showRevoked = $state(false);

  let pairName = $state("Téléphone (Gotify)");
  let pairing = $state<{ items: Usage[]; expires: number } | null>(null);
  let nativeName = $state("Téléphone");
  // The APK on offer (null: none, or not loaded yet).
  let nativeApp = $state<{ version_name: string; size: number; url: string } | null>(null);
  let nativePairing = $state<{ items: Usage[]; expires: number; link: string } | null>(null);

  const active = $derived((devices ?? []).filter((d) => !d.revoked_at));
  const revoked = $derived((devices ?? []).filter((d) => d.revoked_at));

  async function load() {
    try {
      devices = (await api.devices()).devices;
    } catch (e) {
      error = app.failed(e);
    }
  }
  onMount(() => {
    void load();
    api.nativeApp().then(
      (a) => (nativeApp = a),
      () => (nativeApp = null), // 404: this server offers no app
    );
  });

  async function rename(e: SubmitEvent, id: number) {
    e.preventDefault();
    try {
      await api.renameDevice(id, renameValue);
      renaming = null;
      error = null;
      await load();
    } catch (err) {
      error = app.failed(err);
    }
  }

  async function revoke(d: DeviceInfo) {
    try {
      await api.revokeDevice(d.id);
      error = null;
    } catch (err) {
      error = app.failed(err);
    }
    revoking = null;
    if (d.current) {
      void app.logout(); // this session is gone
      return;
    }
    await load();
  }

  async function pair(e: SubmitEvent) {
    e.preventDefault();
    try {
      const res = await api.pairingCode("gotify", pairName);
      pairing = {
        expires: res.expires_at,
        items: [
          { label: "URL du serveur", text: location.origin },
          { label: "Mot de passe (code d'appairage)", text: res.code },
        ],
      };
      error = null;
    } catch (err) {
      error = app.failed(err);
    }
  }

  async function pairNative(e: SubmitEvent) {
    e.preventDefault();
    try {
      const res = await api.pairingCode("native", nativeName);
      const link = `heraut://pair?server=${encodeURIComponent(location.origin)}&code=${encodeURIComponent(res.code)}`;
      nativePairing = {
        expires: res.expires_at,
        link,
        items: [
          { label: "URL du serveur", text: location.origin },
          { label: "Code d'appairage", text: res.code },
        ],
      };
      error = null;
    } catch (err) {
      error = app.failed(err);
    }
  }

  function transportLabel(kind: string): string {
    return (
      {
        gotify_ws: "WebSocket Gotify",
        webpush: "Web Push",
        unifiedpush: "UnifiedPush",
        native_stream: "Connexion permanente",
      }[kind] ?? kind
    );
  }
</script>

<section>
  <h2>Appareils</h2>
  <p class="hint-text">
    Les navigateurs et applications connectés. Révoquer un appareil ferme ses sessions immédiatement.
  </p>
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  {#if devices === null && !error}<p class="hint-text">Chargement…</p>{/if}

  <ul class="list">
    {#each active as d (d.id)}
      <li class="item">
        <div class="main">
          {#if renaming === d.id}
            <form class="rename" onsubmit={(e) => rename(e, d.id)}>
              <input bind:value={renameValue} maxlength="100" aria-label="Nom de l'appareil" required />
              <button class="btn primary small" type="submit">Enregistrer</button>
              <button class="btn ghost small" type="button" onclick={() => (renaming = null)}>Annuler</button>
            </form>
          {:else}
            <div class="name">
              {d.name}
              <span class="tag">{deviceKindLabel(d.kind)}</span>
              {#if d.current}<span class="tag ok">cet appareil</span>{/if}
            </div>
          {/if}
          <div class="meta">
            {#if d.last_seen_at}
              vu <time title={fullDate(d.last_seen_at)}>{shortDate(d.last_seen_at)}</time>
            {:else}
              jamais vu
            {/if}
            · ajouté <time title={fullDate(d.created_at)}>{shortDate(d.created_at)}</time>
            {#each d.transports as t (t.id)}
              · {transportLabel(t.kind)}
              {#if !t.enabled}<span class="tag bad">désactivé</span>{/if}
            {/each}
          </div>
        </div>
        <div class="actions-row">
          {#if revoking === d.id}
            <span class="confirm">{d.current ? "Révoquer cet appareil te déconnecte ici." : "Révoquer cet appareil ?"}</span>
            <button class="btn danger small" onclick={() => revoke(d)}>Révoquer</button>
            <button class="btn ghost small" onclick={() => (revoking = null)}>Annuler</button>
          {:else if renaming !== d.id}
            <button class="btn small" onclick={() => ((renaming = d.id), (renameValue = d.name))}>Renommer</button>
            <button class="btn ghost small" onclick={() => (revoking = d.id)}>Révoquer</button>
          {/if}
        </div>
      </li>
    {/each}
  </ul>

  {#if revoked.length > 0}
    <button class="btn ghost small" onclick={() => (showRevoked = !showRevoked)}>
      {showRevoked ? "▾" : "▸"} Appareils révoqués ({revoked.length})
    </button>
    {#if showRevoked}
      <ul class="list">
        {#each revoked as d (d.id)}
          <li class="item revoked">
            <div class="main">
              <div class="name">{d.name} <span class="tag">{deviceKindLabel(d.kind)}</span></div>
              <div class="meta">révoqué <time title={fullDate(d.revoked_at!)}>{shortDate(d.revoked_at!)}</time></div>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

<section>
  <h2>Connecter l'app Héraut (Android)</h2>
  <p class="hint-text">
    L'application Android reçoit les notifications même téléphone en veille, par une connexion qu'elle garde ouverte
    avec le serveur. Dans l'app, saisis l'URL du serveur et le code ci-dessous. Si tu ouvres cette page sur le téléphone,
    le bouton « Ouvrir dans l'app » remplit tout. Le code ne sert qu'une fois et expire au bout de 10 minutes.
  </p>
  {#if nativeApp}
    <p class="hint-text">
      <a class="btn" href={nativeApp.url} download>Télécharger l'app</a>
      version {nativeApp.version_name}, {(nativeApp.size / 1048576).toFixed(1)} Mo. Ensuite, elle se met à jour seule
      depuis ce serveur.
    </p>
  {:else}
    <p class="hint-text">Ce serveur ne propose pas encore l'APK (il arrive avec le déploiement d'une version).</p>
  {/if}
  {#if nativePairing}
    <SecretBox
      title="Code d'appairage"
      items={nativePairing.items}
      note="Valable jusqu'à {shortDate(nativePairing.expires)}, une seule fois."
      close={() => ((nativePairing = null), void load())}
    />
    <p><a class="btn" href={nativePairing.link}>Ouvrir dans l'app</a></p>
  {:else}
    <form class="pair" onsubmit={pairNative}>
      <input bind:value={nativeName} maxlength="100" aria-label="Nom de l'appareil" required />
      <button class="btn primary" type="submit">Générer un code</button>
    </form>
  {/if}
</section>

<section>
  <h2>Connecter l'app Gotify</h2>
  <p class="hint-text">
    Dans l'application Android Gotify : saisis l'URL du serveur, n'importe quel nom d'utilisateur, et le code ci-dessous
    comme mot de passe. Le code ne sert qu'une fois et expire au bout de 10 minutes. Il faut que la compatibilité
    Gotify soit activée sur le serveur (<span class="mono">HERAUT_GOTIFY_CLIENT_COMPAT=true</span>).
  </p>
  {#if pairing}
    <SecretBox
      title="Code d'appairage"
      items={pairing.items}
      note="Valable jusqu'à {shortDate(pairing.expires)}, une seule fois."
      close={() => ((pairing = null), void load())}
    />
  {:else}
    <form class="pair" onsubmit={pair}>
      <input bind:value={pairName} maxlength="100" aria-label="Nom de l'appareil" required />
      <button class="btn primary" type="submit">Générer un code</button>
    </form>
  {/if}
</section>

<style>
  section + section {
    margin-top: 2rem;
  }
  h2 {
    margin: 0 0 0.5rem;
    font-size: 1.05rem;
    color: var(--text-strong);
  }
  .hint-text {
    margin: 0 0 1rem;
  }
  .list {
    list-style: none;
    margin: 0 0 1rem;
    padding: 0;
  }
  .item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    padding: 0.6rem 0;
    border-bottom: 1px solid var(--border);
  }
  .item.revoked {
    opacity: 0.7;
  }
  .main {
    flex: 1;
    min-width: 14rem;
  }
  .name {
    color: var(--text-strong);
    font-weight: 500;
  }
  .meta {
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .confirm {
    font-size: 0.85rem;
    color: var(--danger);
  }
  .rename,
  .pair {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .rename input,
  .pair input {
    flex: 1;
    min-width: 10rem;
    max-width: 22rem;
  }
</style>
