<script lang="ts">
  // Push notifications of this browser: subscribe, pause, test, and the
  // payload mode (content in the push, or only a signal).
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { app } from "../lib/app.svelte";
  import * as push from "../lib/push";
  import type { PayloadMode, Transport } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import { dateFormat } from "../lib/format";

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

<section class="panel push">
  <h2>{t("push.title")}</h2>
  {#if !supported}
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
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={() => enable()}>{t("push.enable")}</button>
    </div>
  {:else if !wp.enabled && wp.disabled_reason === "user"}
    <p class="hint-text">{t("push.paused")}</p>
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={() => pause(true)}>{t("push.resume")}</button>
      <button class="btn" disabled={busy} onclick={disable}>{t("push.disable")}</button>
    </div>
  {:else if !wp.enabled}
    <p class="form-warn">
      {t("push.stopped", { reason: reason(wp.disabled_reason) })}
    </p>
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={() => enable(true)}>{t("push.reenable")}</button>
      <button class="btn" disabled={busy} onclick={disable}>{t("push.disable")}</button>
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
    <div class="actions-row">
      <button class="btn primary" disabled={busy} onclick={test}>{t("push.test")}</button>
      <button class="btn" disabled={busy} onclick={() => pause(false)}>{t("push.pause")}</button>
      <button class="btn" disabled={busy} onclick={disable}>{t("push.disable")}</button>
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
