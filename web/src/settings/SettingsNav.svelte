<script lang="ts" module>
  import type { IconName } from "../components/Icon.svelte";
  import type { SettingsTab } from "../lib/router";

  export const SECTION_ICON: Record<SettingsTab, IconName> = {
    channels: "hash",
    tokens: "key",
    preview: "eye",
    devices: "monitor",
    notifications: "bell",
    appearance: "contrast",
    app: "phone",
  };
</script>

<script lang="ts">
  // The sections of the settings: a column in place of the channel list
  // on a computer ("side"), the screen "/settings" on a phone ("list",
  // each section with a line about it). At the bottom: the connection,
  // the server and the versions.
  import { app } from "../lib/app.svelte";
  import { settingsPath } from "../lib/router";
  import { appSettings, appVersion } from "../lib/native";
  import { t } from "../lib/i18n.svelte";
  import Icon from "../components/Icon.svelte";

  let { variant = "side" }: { variant?: "side" | "list" } = $props();

  const tabs = $derived<SettingsTab[]>([
    "channels",
    "tokens",
    "preview",
    "devices",
    "notifications",
    "appearance",
    // In the Android app only: its connection, version and unpairing.
    ...(appSettings ? (["app"] as const) : []),
  ]);
  const current = $derived(variant === "side" ? app.route.settings : null);
  const linkLabel = $derived({ live: t("sidebar.link.live"), connecting: t("sidebar.link.connecting"), offline: t("sidebar.link.offline") });

  function select(e: MouseEvent, id: SettingsTab) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.goSettings(id);
  }
  // Back to the channel last open, or the home page.
  function back(e: MouseEvent) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.navigate(app.lastPath || "/");
  }
</script>

<nav class="settings-nav {variant}" aria-label={t("settings.sections")}>
  {#if variant === "side"}
    <a class="row back" href={app.lastPath || "/"} onclick={back}><Icon name="back" size={17} />{t("settings.back")}</a>
    <h2>{t("settings.title")}</h2>
  {/if}
  <div class="rows">
    {#each tabs as id (id)}
      <a
        class="row"
        href={settingsPath(id)}
        class:current={current === id}
        aria-current={current === id ? "page" : undefined}
        onclick={(e) => select(e, id)}
      >
        <span class="icon"><Icon name={SECTION_ICON[id]} size={variant === "list" ? 20 : 17} /></span>
        {#if variant === "list"}
          <span class="texts"><span class="name">{t(`settings.tab.${id}`)}</span><span class="about">{t(`settings.about.${id}`)}</span></span>
          <span class="go"><Icon name="forward" size={18} /></span>
        {:else}
          <span class="name">{t(`settings.tab.${id}`)}</span>
        {/if}
      </a>
    {/each}
  </div>
  <footer>
    <span class="link {app.link}" role="img" aria-label={linkLabel[app.link]} title={linkLabel[app.link]}></span>
    <span class="host" title={t("sidebar.server")}>{location.host}</span>
    <span class="versions">
      {#if appVersion}<span title={t("settings.version.app.title")}>{t("settings.version.app", { version: appVersion })}</span>{/if}
      {#if app.serverVersion}<span title={t("settings.version.server.title")}>{app.serverVersion}</span>{/if}
    </span>
  </footer>
</nav>

<style>
  .settings-nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .settings-nav.side {
    height: 100%;
    padding: 20px 12px;
    background: var(--bg-side);
    border-right: 1px solid var(--border);
  }
  .settings-nav.list {
    flex: 1;
    padding: 12px;
  }
  h2 {
    margin: 0;
    padding: 14px 10px 8px;
    font-size: 1rem;
    line-height: 1.375rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .rows {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 10px;
    border-radius: 8px;
    color: var(--text-muted);
    transition:
      background-color var(--dur-fast) ease-out,
      color var(--dur-fast) ease-out;
  }
  .row:hover {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .row.current {
    background: var(--bg-active);
    color: var(--text-strong);
    font-weight: 550;
  }
  .row.back {
    gap: 8px;
  }
  .icon {
    flex: none;
    display: grid;
    place-items: center;
  }
  /* The phone's list: rows of two lines, a chevron at the end. */
  .list .rows {
    gap: 4px;
  }
  .list .row {
    height: auto;
    min-height: 60px;
    gap: 14px;
    padding: 8px 12px;
    color: var(--text);
  }
  .texts {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .list .name {
    font-weight: 550;
    color: var(--text-strong);
  }
  .about {
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .go {
    flex: none;
    display: grid;
    color: var(--text-muted);
  }
  footer {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: auto;
    padding: 12px 0 0 10px;
    border-top: 1px solid var(--border);
  }
  .link {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
  }
  .link.live {
    background: var(--ok);
  }
  .link.offline {
    background: var(--danger);
  }
  .host {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .versions {
    flex: none;
    display: flex;
    gap: 8px;
    font-size: 0.6875rem;
    line-height: 0.875rem;
    color: var(--text-muted);
    user-select: all;
  }
  @media (prefers-reduced-motion: reduce) {
    .row {
      transition: none;
    }
  }
</style>
