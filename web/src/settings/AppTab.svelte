<script lang="ts">
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  // The Android app's own state and settings (app v0.6.1 and later): its
  // connection, versions, updates, and unpairing. Read from the app every
  // second while shown.
  import { onMount } from "svelte";
  import { app } from "../lib/app.svelte";
  import { appInfo, bridge, type AppInfo } from "../lib/native";
  import { t } from "../lib/i18n.svelte";

  let info = $state<AppInfo | null>(appInfo());
  let confirming = $state(false);
  onMount(() => {
    const timer = setInterval(() => (info = appInfo()), 1000);
    return () => clearInterval(timer);
  });

  const host = $derived(info?.server.replace(/^https?:\/\//, "") ?? "");

  const connection = $derived.by((): { text: string; tone: "ok" | "warn" | "bad" } => {
    switch (info?.connection) {
      case "connected":
        return { text: t("app.connected", { host }), tone: "ok" };
      case "waiting":
        return {
          text: info.connection_detail ? t("app.offline.detail", { detail: info.connection_detail }) : t("app.offline"),
          tone: "bad",
        };
      case "revoked":
        return { text: t("app.revoked"), tone: "bad" };
      case "stopped":
        return { text: t("app.stopped"), tone: "warn" };
      default:
        return { text: t("app.connecting", { host }), tone: "warn" };
    }
  });

  const update = $derived.by((): string => {
    if (!info) return "";
    const latest = info.latest_version_name;
    switch (info.update) {
      case "checking":
        return t("search.searching");
      case "up_to_date":
        return t("app.update.upToDate");
      case "installing":
        return t("app.update.installing", { version: latest ?? "" });
      case "needs_permission":
        return t("app.update.permission", { version: latest ?? "" });
      case "no_apk":
        return t("app.update.noApk");
      case "error":
        return t("app.update.error");
      default:
        return t("app.update.notYet");
    }
  });
</script>

{#if !info}
  <p class="hint-text">{t("app.onlyInApp")}</p>
{:else}
  <section>
    <h2 class="settings-h2">{t("app.connection")}</h2>
    <div class="card">
    <p class="status {connection.tone}"><span class="dot" aria-hidden="true"></span>{connection.text}</p>
    <dl>
      <dt>{t("notifications.device")}</dt>
      <dd>{info.device_name || "—"}</dd>
      <dt>{t("app.server")}</dt>
      <dd>{host}{app.serverVersion ? ` · ${app.serverVersion}` : ""}</dd>
    </dl>
    </div>
  </section>

  <section>
    <h2 class="settings-h2">{t("app.version")}</h2>
    <div class="card">
    <dl>
      <dt>{t("app.installed")}</dt>
      <dd>{info.version_name} <span class="muted">(code {info.version_code})</span></dd>
      <dt>{t("app.update")}</dt>
      <dd>{update}</dd>
    </dl>
    <p class="hint-text">{t("app.update.hint")}</p>
    <div class="actions-row">
      <button class="btn" disabled={info.update === "checking"} onclick={() => bridge?.checkUpdate?.()}>
        {t("app.update.check")}
      </button>
      <button class="btn ghost" onclick={() => bridge?.openAppSettings?.()}>{t("app.androidSettings")}</button>
    </div>
    </div>
  </section>

  <section>
    <h2 class="settings-h2">{t("app.thisPhone")}</h2>
    <div class="actions-row">
      <ConfirmButton
        label={t("app.unpair")}
        small={false}
        armed={confirming}
        onarm={() => (confirming = true)}
        ondisarm={() => (confirming = false)}
        onconfirm={() => bridge?.unpair?.()}
      />
      {#if confirming}
        <ConfirmText>
          <p>
            {t("app.unpair.confirm")}
          </p>
        </ConfirmText>
      {/if}
    </div>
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
  .card {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-raised);
  }
  .hint-text {
    margin: 0;
  }
  .status {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-weight: 550;
    color: var(--text-strong);
  }
  .dot {
    width: 8px;
    height: 8px;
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
    gap: 8px 16px;
    margin: 0;
  }
  dt {
    font-size: 0.8125rem;
    color: var(--text-muted);
  }
  dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .muted {
    color: var(--text-muted);
    font-size: 0.75rem;
  }
</style>
