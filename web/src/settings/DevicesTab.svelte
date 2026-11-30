<script lang="ts">
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  // Devices: rename, revoke, and pair heraut's Android app.
  import { onMount } from "svelte";
  import { api, ApiError } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { fullDate, shortDate } from "../lib/format";
  import { deviceKindLabel, type Usage } from "../lib/settings";
  import type { DeviceInfo } from "../lib/types";
  import { inApp } from "../lib/native";
  import SecretBox from "./SecretBox.svelte";
  import Icon from "../components/Icon.svelte";
  import PasswordInput from "../components/PasswordInput.svelte";
  import { locale, t } from "../lib/i18n.svelte";

  let devices = $state<DeviceInfo[] | null>(null);
  let error = $state<string | null>(null);
  let renaming = $state<number | null>(null);
  let renameValue = $state("");
  let revoking = $state<number | null>(null);
  let showRevoked = $state(false);

  let nativeName = $state(t("devices.phone"));
  // The APK on offer (null: none, or not loaded yet).
  let nativeApp = $state<{ version_name: string; size: number; url: string } | null>(null);
  let nativePairing = $state<{ items: Usage[]; expires: number; link: string } | null>(null);

  // The login password: null until known.
  let hasPassword = $state<boolean | null>(null);
  let pwCurrent = $state("");
  let pwNew = $state("");
  let pwError = $state<string | null>(null);
  let pwDone = $state<string | null>(null);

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
    api.provider().then(
      (p) => (hasPassword = p.password),
      () => (hasPassword = null),
    );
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

  async function pairNative(e: SubmitEvent) {
    e.preventDefault();
    try {
      const res = await api.pairingCode("native", nativeName);
      const link = `heraut://pair?server=${encodeURIComponent(location.origin)}&code=${encodeURIComponent(res.code)}`;
      nativePairing = {
        expires: res.expires_at,
        link,
        items: [
          { label: t("devices.serverUrl"), text: location.origin },
          { label: t("devices.pairingCode"), text: res.code },
        ],
      };
      error = null;
    } catch (err) {
      error = app.failed(err);
    }
  }

  async function changePassword(e: SubmitEvent) {
    e.preventDefault();
    pwDone = null;
    if ([...pwNew].length < 8) {
      pwError = t("password.short");
      return;
    }
    try {
      const res = await api.changePassword(pwCurrent, pwNew);
      pwCurrent = pwNew = "";
      pwError = null;
      pwDone = t("password.changed", { count: res.sessions_closed });
      await load();
    } catch (err) {
      pwError = err instanceof ApiError && err.code === "wrong_password" ? t("password.wrong") : app.failed(err);
    }
  }

  function transportLabel(kind: string): string {
    return (
      {
        webpush: "Web Push",
        unifiedpush: "UnifiedPush",
        native_stream: t("devices.transport.stream"),
      }[kind] ?? kind
    );
  }
</script>

<section>
  <h2>{t("settings.tab.devices")}</h2>
  <p class="hint-text">{t("devices.hint")}</p>
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  {#if devices === null && !error}<p class="hint-text">{t("common.loading")}</p>{/if}

  <ul class="list">
    {#each active as d (d.id)}
      <li class="item">
        <div class="main">
          {#if renaming === d.id}
            <form class="rename" onsubmit={(e) => rename(e, d.id)}>
              <input bind:value={renameValue} maxlength="100" aria-label={t("devices.name")} required />
              <button class="btn primary small" type="submit">{t("common.save")}</button>
              <button class="btn ghost small" type="button" onclick={() => (renaming = null)}>{t("common.cancel")}</button>
            </form>
          {:else}
            <div class="name">
              {d.name}
              <span class="tag">{deviceKindLabel(d.kind)}</span>
              {#if d.current}<span class="tag ok">{t("devices.current")}</span>{/if}
            </div>
          {/if}
          <div class="meta">
            {#if d.last_seen_at}
              {t("devices.seen")} <time title={fullDate(d.last_seen_at)}>{shortDate(d.last_seen_at)}</time>
            {:else}
              {t("devices.neverSeen")}
            {/if}
            · {t("devices.added")} <time title={fullDate(d.created_at)}>{shortDate(d.created_at)}</time>
            {#each d.transports as tr (tr.id)}
              · {transportLabel(tr.kind)}
              {#if !tr.enabled}<span class="tag bad">{t("devices.transport.off")}</span>{/if}
            {/each}
          </div>
        </div>
        <div class="actions-row">
          {#if renaming !== d.id}
            <button class="btn small" onclick={() => ((renaming = d.id), (renameValue = d.name))}>{t("devices.rename")}</button>
            <ConfirmButton
              label={t("tokens.revoke")}
              armed={revoking === d.id}
              onarm={() => (revoking = d.id)}
              ondisarm={() => (revoking = null)}
              onconfirm={() => revoke(d)}
            />
          {/if}
        </div>
        {#if revoking === d.id}
          <ConfirmText>
            <p>{d.current ? t("devices.revoke.current") : t("devices.revoke.confirm")}</p>
          </ConfirmText>
        {/if}
      </li>
    {/each}
  </ul>

  {#if revoked.length > 0}
    <button class="btn ghost small toggle" onclick={() => (showRevoked = !showRevoked)}>
      <span class="chevron" class:folded={!showRevoked}><Icon name="chevron" size={14} /></span>
      {t("devices.revoked", { count: revoked.length })}
    </button>
    {#if showRevoked}
      <ul class="list">
        {#each revoked as d (d.id)}
          <li class="item revoked">
            <div class="main">
              <div class="name">{d.name} <span class="tag">{deviceKindLabel(d.kind)}</span></div>
              <div class="meta">{t("tokens.revokedTag")} <time title={fullDate(d.revoked_at!)}>{shortDate(d.revoked_at!)}</time></div>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

<!-- Hidden in the app itself: it is already installed and paired. -->
{#if !inApp}
<section>
  <h2>{t("devices.app.title")}</h2>
  <p class="hint-text">{t("devices.app.hint")}</p>
  {#if nativeApp}
    <p class="hint-text">
      <a class="btn" href={nativeApp.url} download>{t("devices.app.download")}</a>
      {t("devices.app.version", { version: nativeApp.version_name, size: (nativeApp.size / 1048576).toLocaleString(locale(), { maximumFractionDigits: 1, minimumFractionDigits: 1 }) })}
    </p>
  {:else}
    <p class="hint-text">{t("devices.app.none")}</p>
  {/if}
  {#if nativePairing}
    <SecretBox
      title={t("devices.pairingCode")}
      items={nativePairing.items}
      note={t("devices.pairing.valid", { date: shortDate(nativePairing.expires) })}
      close={() => ((nativePairing = null), void load())}
    />
    <p><a class="btn" href={nativePairing.link}>{t("devices.pairing.open")}</a></p>
  {:else}
    <form class="pair" onsubmit={pairNative}>
      <input bind:value={nativeName} maxlength="100" aria-label={t("devices.name")} required />
      <button class="btn primary" type="submit">{t("devices.pairing.generate")}</button>
    </form>
  {/if}
</section>
{/if}

{#if hasPassword !== null}
<section>
  <h2>{t("password.title")}</h2>
  {#if hasPassword}
    <p class="hint-text">{t("password.hint")}</p>
    {#if pwError}<p class="form-error" role="alert">{pwError}</p>{/if}
    {#if pwDone}<p class="hint-text ok" role="status">{pwDone}</p>{/if}
    <form class="password" onsubmit={changePassword}>
      <PasswordInput bind:value={pwCurrent} label={t("password.current")} />
      <PasswordInput bind:value={pwNew} label={t("password.new")} autocomplete="new-password" />
      <div><button class="btn primary" type="submit">{t("password.change")}</button></div>
    </form>
  {:else}
    <p class="hint-text">{t("password.none")} <code>heraut admin password</code></p>
  {/if}
</section>
{/if}

<style>
  /* As the revoked tokens' toggle (TokensTab). */
  .toggle {
    margin-top: 0.5rem;
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .chevron {
    display: inline-flex;
    transition: transform 150ms ease-out;
  }
  .chevron.folded {
    transform: rotate(-90deg);
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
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
  .password {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    max-width: 22rem;
  }
  .ok {
    color: var(--ok);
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
