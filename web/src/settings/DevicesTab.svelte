<script lang="ts">
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import DemoUnavailable from "../components/DemoUnavailable.svelte";
  import { DEMO } from "../lib/demo";
  import ConfirmText from "../components/ConfirmText.svelte";
  // Devices: rename, revoke, and pair heraut's Android app.
  import { onMount } from "svelte";
  import { api, ApiError } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import { fullDate, shortDate } from "../lib/format";
  import { deviceKindLabel, type Usage } from "../lib/settings";
  import type { DeviceInfo } from "../lib/types";
  import { inApp } from "../lib/native";
  import Icon from "../components/Icon.svelte";
  import PasswordInput from "../components/PasswordInput.svelte";
  import { locale, t } from "../lib/i18n.svelte";
  import { PHONE } from "../lib/swipe";

  // A phone: Renommer and Révoquer as icons at the end of the row.
  let phone = $state(matchMedia(PHONE).matches);
  $effect(() => {
    const mq = matchMedia(PHONE);
    const on = () => (phone = mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  });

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

  let copied = $state<string | null>(null);
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = text;
      setTimeout(() => (copied = copied === text ? null : copied), 2000);
    } catch {
      copied = null; // no clipboard (plain http): the text stays selectable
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
  <p class="hint-text">{t("devices.hint")}</p>
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  {#if devices === null && !error}<p class="hint-text">{t("common.loading")}</p>{/if}

  {#if active.length > 0}
    <ul class="list-card">
      {#each active as d (d.id)}
        <li>
          <div class="item">
            <span class="kind" aria-hidden="true"><Icon name={d.kind === "android" ? "phone" : "monitor"} size={18} /></span>
            <div class="main">
              {#if renaming === d.id}
                <form class="rename" onsubmit={(e) => rename(e, d.id)}>
                  <input bind:value={renameValue} maxlength="100" aria-label={t("devices.name")} required />
                  <button class="btn primary small" type="submit">{t("common.save")}</button>
                  <button class="btn ghost small" type="button" onclick={() => (renaming = null)}>{t("common.cancel")}</button>
                </form>
              {:else}
                <span class="name">
                  <span class="label">{d.name}</span>
                  <span class="tag">{deviceKindLabel(d.kind)}</span>
                  {#if d.current}<span class="tag ok">{t("devices.current")}</span>{/if}
                </span>
              {/if}
              <span class="meta">
                {#each d.transports as tr (tr.id)}
                  {transportLabel(tr.kind)}{#if !tr.enabled}{" "}<span class="off">({t("devices.transport.off")})</span>{/if}{" · "}
                {/each}
                {#if d.last_seen_at}
                  {t("devices.seen")} <time title={fullDate(d.last_seen_at)}>{shortDate(d.last_seen_at)}</time>
                {:else}
                  {t("devices.neverSeen")}
                {/if}
                · {t("devices.added")} <time title={fullDate(d.created_at)}>{shortDate(d.created_at)}</time>
              </span>
            </div>
            {#if renaming !== d.id}
              <div class="buttons">
                {#if phone}
                  <button
                    class="btn icon-btn"
                    onclick={() => ((renaming = d.id), (renameValue = d.name))}
                    aria-label={t("devices.rename") + " : " + d.name}
                    title={t("devices.rename")}><Icon name="edit" size={18} /></button
                  >
                {:else}
                  <button class="btn small" onclick={() => ((renaming = d.id), (renameValue = d.name))}>{t("devices.rename")}</button>
                {/if}
                <ConfirmButton
                  label={t("tokens.revoke")}
                  icon={phone ? "ban" : undefined}
                  armed={revoking === d.id}
                  onarm={() => (revoking = d.id)}
                  ondisarm={() => (revoking = null)}
                  onconfirm={() => revoke(d)}
                />
              </div>
            {/if}
          </div>
          {#if revoking === d.id}
            <div class="confirm">
              <ConfirmText>
                <p>{d.current ? t("devices.revoke.current") : t("devices.revoke.confirm")}</p>
              </ConfirmText>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  {#if revoked.length > 0}
    <button class="toggle" aria-expanded={showRevoked} onclick={() => (showRevoked = !showRevoked)}>
      <span class="chevron" class:folded={!showRevoked}><Icon name="chevron" size={14} /></span>
      {t("devices.revoked", { count: revoked.length })}
    </button>
    {#if showRevoked}
      <ul class="list-card">
        {#each revoked as d (d.id)}
          <li>
            <div class="item revoked">
              <span class="kind" aria-hidden="true"><Icon name={d.kind === "android" ? "phone" : "monitor"} size={18} /></span>
              <div class="main">
                <span class="name"><span class="label">{d.name}</span> <span class="tag">{deviceKindLabel(d.kind)}</span></span>
                <span class="meta">{t("tokens.revokedTag")} <time title={fullDate(d.revoked_at!)}>{shortDate(d.revoked_at!)}</time></span>
              </div>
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
    <h2 class="settings-h2">{t("devices.app.title")}</h2>
    {#if DEMO}
      <DemoUnavailable glyph="phone" text={t("demo.unavailable.app")} />
    {:else}
    <div class="pair-card">
      <div class="pair-about">
        <p>{t("devices.app.hint")}</p>
        {#if nativeApp}
          <div class="download">
            <a class="btn" href={nativeApp.url} download><Icon name="download" size={16} />{t("devices.app.download")}</a>
            <span class="muted"
              >{t("devices.app.version", {
                version: nativeApp.version_name,
                size: (nativeApp.size / 1048576).toLocaleString(locale(), { maximumFractionDigits: 1, minimumFractionDigits: 1 }),
              })}</span
            >
          </div>
        {:else}
          <p class="muted">{t("devices.app.none")}</p>
        {/if}
      </div>
      <div class="pair-code">
        {#if nativePairing}
          <dl>
            {#each nativePairing.items as u (u.label)}
              <dt>{u.label}</dt>
              <dd>
                <span class="mono value">{u.text}</span>
                <button
                  class="copy"
                  onclick={() => copy(u.text)}
                  aria-label={t("common.copy") + " : " + u.label}
                  title={copied === u.text ? t("common.copied") : t("common.copy")}
                  ><Icon name={copied === u.text ? "check" : "copy"} size={16} /></button
                >
              </dd>
            {/each}
          </dl>
          <p class="muted">{t("devices.pairing.valid", { date: shortDate(nativePairing.expires) })}</p>
          <div class="actions-row">
            <a class="btn primary" href={nativePairing.link}>{t("devices.pairing.open")}</a>
            <button class="btn ghost" onclick={() => ((nativePairing = null), void load())}>{t("secret.done")}</button>
          </div>
        {:else}
          <form class="pair" onsubmit={pairNative}>
            <label class="sub" for="pair-name">{t("devices.name")}</label>
            <input id="pair-name" bind:value={nativeName} maxlength="100" required />
            <button class="btn primary" type="submit">{t("devices.pairing.generate")}</button>
          </form>
        {/if}
      </div>
    </div>
    {/if}
  </section>
{/if}

{#if DEMO}
  <section>
    <h2 class="settings-h2">{t("password.title")}</h2>
    <DemoUnavailable glyph="key" text={t("demo.unavailable.password")} />
  </section>
{:else if hasPassword !== null}
  <section>
    <h2 class="settings-h2">{t("password.title")}</h2>
    {#if hasPassword}
      <p class="hint-text">{t("password.hint")}</p>
      {#if pwError}<p class="form-error" role="alert">{pwError}</p>{/if}
      {#if pwDone}<p class="hint-text ok" role="status">{pwDone}</p>{/if}
      <form class="password" onsubmit={changePassword}>
        <PasswordInput bind:value={pwCurrent} label={t("password.current")} />
        <PasswordInput bind:value={pwNew} label={t("password.new")} autocomplete="new-password" />
        <button class="btn primary" type="submit">{t("password.change")}</button>
      </form>
    {:else}
      <p class="hint-text">{t("password.none")} <code>heraut admin password</code></p>
    {/if}
  </section>
{/if}

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  section + section {
    margin-top: 32px;
  }
  .hint-text {
    margin: 0;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 56px;
    padding: 8px 12px 8px 16px;
  }
  .item.revoked {
    opacity: 0.7;
  }
  .kind {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
    color: var(--text-muted);
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .name {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 4px 8px;
    min-width: 0;
  }
  .label {
    color: var(--text-strong);
    font-weight: 550;
    overflow-wrap: anywhere;
  }
  .meta {
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .off {
    color: var(--danger);
  }
  .buttons {
    flex: none;
    display: flex;
    gap: 6px;
  }
  .confirm {
    padding: 0 16px 12px;
  }
  .rename {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 4px;
  }
  .rename input {
    flex: 1;
    min-width: 10rem;
    max-width: 22rem;
  }
  .toggle {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    align-self: flex-start;
    min-height: 36px;
    padding: 0 10px 0 6px;
    border-radius: 8px;
    color: var(--text-muted);
    font-weight: 550;
  }
  .toggle:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .chevron {
    display: inline-flex;
    transition: transform var(--dur-mid) ease-out;
  }
  .chevron.folded {
    transform: rotate(-90deg);
  }
  /* Pairing the Android app: what it is on the left, the code on the right. */
  .pair-card {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-raised);
    overflow: hidden;
  }
  .pair-about,
  .pair-code {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
  }
  .pair-code {
    border-left: 1px solid var(--border);
  }
  .pair-about p,
  .pair-code p {
    margin: 0;
  }
  .download {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .muted {
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .pair {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
  .pair input {
    width: 100%;
  }
  .sub {
    font-size: 0.75rem;
    font-weight: 550;
    color: var(--text-muted);
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    align-items: center;
    gap: 8px 12px;
    margin: 0;
  }
  dt {
    font-size: 0.75rem;
    font-weight: 550;
    color: var(--text-muted);
  }
  dd {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    min-width: 0;
  }
  .value {
    min-width: 0;
    overflow-wrap: anywhere;
    color: var(--text-strong);
    user-select: all;
  }
  .copy {
    flex: none;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 8px;
    color: var(--text-muted);
  }
  .copy:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .password {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 12px;
  }
  .password > :global(*:not(button)) {
    flex: 1;
    min-width: 12rem;
    max-width: 18rem;
  }
  .ok {
    color: var(--ok);
  }
  @media (max-width: 760px) {
    .item {
      flex-wrap: wrap;
      padding: 8px 8px 8px 12px;
    }
    .btn.icon-btn {
      width: 44px;
      height: 44px;
      padding: 0;
      border-radius: 8px;
    }
    .pair-card {
      grid-template-columns: minmax(0, 1fr);
    }
    .pair-code {
      border-left: 0;
      border-top: 1px solid var(--border);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
