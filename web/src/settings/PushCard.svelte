<script lang="ts">
  // Push notifications of this browser: subscribe, pause, test, and the
  // payload mode (content in the push, or only a signal).
  import { onMount } from "svelte";
  import DemoUnavailable from "../components/DemoUnavailable.svelte";
  import { DEMO } from "../lib/demo";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import * as push from "../lib/push";
  import type { PayloadMode, Transport } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import { dateFormat } from "../lib/format";
  import Icon from "../components/Icon.svelte";
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";

  // Désactiver drops the subscription: it asks once.
  let confirmOff = $state(false);

  let transports = $state<Transport[]>([]);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let info = $state<string | null>(null);

  const supported = push.supported();
  const dev = import.meta.env.DEV;
  const wp = $derived(transports.find((x) => x.kind === "webpush"));
  const permission = $derived(supported ? Notification.permission : "denied");

  function reason(r: string | undefined | null): string {
    if (r === "gone") return t("push.reason.gone");
    if (r === "too_many_failures") return t("push.reason.failures");
    return t("push.reason.other");
  }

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

  const enable = (fresh = false) => act(() => push.enable(wp?.payload_mode, fresh));
  const disable = () => act(() => push.disable(transports));
  const pause = (on: boolean) => act(() => api.updateTransport(wp!.id, { enabled: on }));
  const test = () => act(() => api.testTransport(wp!.id), t("push.testSent"));
  const setMode = (mode: PayloadMode) => act(() => api.updateTransport(wp!.id, { payload_mode: mode }));
</script>

<!-- A card: the bell, this browser's state, what can be done. -->
<section class="push" class:on={!!wp?.enabled}>
  <h2><span class="bell" aria-hidden="true"><Icon name={wp?.enabled ? "bell" : "bellOff"} size={18} /></span>{t("push.title")}</h2>
  <div class="body">
  {#if DEMO}
    <DemoUnavailable glyph="bellOff" text={t("demo.unavailable.push")} />
  {:else if !supported}
    <p class="hint-text">{t("push.unsupported")}</p>
  {:else if dev}
    <p class="form-warn">
      <!-- Developers only: not translated. -->
      Vite dev server: the service worker is not running. To test push, run the binary (<code>make build</code>)
      and open its port directly.
    </p>
  {:else if !loaded}
    <p class="hint-text">{t("common.loading")}</p>
  {:else if permission === "denied"}
    <p class="hint-text">{t("push.blocked")}</p>
  {:else if !wp}
    <p class="hint-text">{t("push.off")}</p>
    <div class="actions-row push-actions">
      <button class="btn primary" disabled={busy} onclick={() => enable()}>{t("push.enable")}</button>
    </div>
  {:else if !wp.enabled && wp.disabled_reason === "user"}
    <p class="hint-text">{t("push.paused")}</p>
    <div class="actions-row push-actions">
      <button class="btn primary" disabled={busy} onclick={() => pause(true)}>{t("push.resume")}</button>
      <ConfirmButton
        label={t("push.disable")}
        small={false}
        armed={confirmOff}
        onarm={() => (confirmOff = true)}
        ondisarm={() => (confirmOff = false)}
        onconfirm={() => ((confirmOff = false), disable())}
      />
    </div>
  {:else if !wp.enabled}
    <p class="form-warn">
      {t("push.stopped", { reason: reason(wp.disabled_reason) })}
    </p>
    <div class="actions-row push-actions">
      <button class="btn primary" disabled={busy} onclick={() => enable(true)}>{t("push.reenable")}</button>
      <ConfirmButton
        label={t("push.disable")}
        small={false}
        armed={confirmOff}
        onarm={() => (confirmOff = true)}
        ondisarm={() => (confirmOff = false)}
        onconfirm={() => ((confirmOff = false), disable())}
      />
    </div>
  {:else}
    <p class="hint-text">
      {t("push.on")}
      {#if wp.last_ok_at}{t("push.lastOk", { date: dateFormat({ dateStyle: "short", timeStyle: "medium" }).format(new Date(wp.last_ok_at)) })}{/if}
      {t("push.onScreen")}
    </p>
    <label class="field mode">
      <span>{t("push.payload")}</span>
      <select
        value={wp.payload_mode ?? "content"}
        disabled={busy}
        onchange={(e) => setMode(e.currentTarget.value as PayloadMode)}
      >
        <option value="content">{t("push.payload.content")}</option>
        <option value="signal">{t("push.payload.signal")}</option>
      </select>
    </label>
    <div class="actions-row push-actions">
      <button class="btn primary" disabled={busy} onclick={test}>{t("push.test")}</button>
      <button class="btn danger-outline warn" disabled={busy} onclick={() => pause(false)}>{t("push.pause")}</button>
      <ConfirmButton
        label={t("push.disable")}
        small={false}
        armed={confirmOff}
        onarm={() => (confirmOff = true)}
        ondisarm={() => (confirmOff = false)}
        onconfirm={() => ((confirmOff = false), disable())}
      />
    </div>
  {/if}
  {#if confirmOff}
    <ConfirmText><p>{t("push.disable.confirm")}</p></ConfirmText>
  {/if}
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}
  {#if info}<p class="hint-text" role="status">{info}</p>{/if}
  </div>
</section>

<style>
  /* The title above the card, its icon green when notifications come. */
  .push {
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
  .push.on .bell {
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
  .mode {
    max-width: 32rem;
  }
  @media (max-width: 760px) {
    .body {
      padding: 14px 12px;
    }
    /* Two buttons side by side, halves; a third (the test) above them. */
    .push-actions {
      display: grid;
      grid-template-columns: 1fr 1fr;
    }
    .push-actions > :global(.btn) {
      height: 44px;
    }
    .push-actions > :global(.btn:first-child:nth-last-child(3)),
    .push-actions > :global(.btn:only-child) {
      grid-column: 1 / -1;
    }
  }
</style>
