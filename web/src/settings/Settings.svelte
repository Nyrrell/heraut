<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { settingsPath, type SettingsTab } from "../lib/router";
  import Icon from "../components/Icon.svelte";
  import ChannelsTab from "./ChannelsTab.svelte";
  import DevicesTab from "./DevicesTab.svelte";
  import NotificationsTab from "./NotificationsTab.svelte";
  import TokensTab from "./TokensTab.svelte";
  import PreviewTab from "./PreviewTab.svelte";
  import AppTab from "./AppTab.svelte";
  import AppearanceTab from "./AppearanceTab.svelte";
  import { appSettings, appVersion } from "../lib/native";
  import { t } from "../lib/i18n.svelte";

  let { tab }: { tab: SettingsTab } = $props();

  const tabs = $derived<{ id: SettingsTab; label: string }[]>([
    { id: "channels", label: t("settings.tab.channels") },
    { id: "tokens", label: t("settings.tab.tokens") },
    { id: "preview", label: t("settings.tab.preview") },
    { id: "devices", label: t("settings.tab.devices") },
    { id: "notifications", label: t("settings.tab.notifications") },
    { id: "appearance", label: t("settings.tab.appearance") },
    // In the Android app only: its connection, version and unpairing.
    ...(appSettings ? [{ id: "app" as const, label: t("settings.tab.app") }] : []),
  ]);

  function select(e: MouseEvent, id: SettingsTab) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.goSettings(id);
  }
</script>

<!-- The column is centred; the tabs line up with it. -->
<div class="settings">
  <header>
    <button class="back" onclick={() => app.go(null)} aria-label={t("settings.back")}><Icon name="back" size={22} /></button>
    <h1>{t("settings.title")}</h1>
    <!-- Both versions in the app: they are updated separately. -->
    {#if app.serverVersion || appVersion}
      <span class="version">
        {#if appVersion}<span title={t("settings.version.app.title")}>{t("settings.version.app", { version: appVersion })}</span>{/if}
        {#if app.serverVersion}<span title={t("settings.version.server.title")}>{t("settings.version.server", { version: app.serverVersion })}</span>{/if}
      </span>
    {/if}
  </header>
  <nav aria-label={t("settings.sections")}>
    {#each tabs as tb (tb.id)}
      <a
        href={settingsPath(tb.id)}
        class:active={tab === tb.id}
        aria-current={tab === tb.id ? "page" : undefined}
        onclick={(e) => select(e, tb.id)}>{tb.label}</a
      >
    {/each}
  </nav>
  <div class="content">
    {#key tab}
      {#if tab === "channels"}
        <ChannelsTab />
      {:else if tab === "tokens"}
        <TokensTab />
      {:else if tab === "preview"}
        <PreviewTab />
      {:else if tab === "devices"}
        <DevicesTab />
      {:else if tab === "notifications"}
        <NotificationsTab />
      {:else if tab === "appearance"}
        <AppearanceTab />
      {:else if appSettings}
        <AppTab />
      {:else}
        <ChannelsTab />
      {/if}
    {/key}
  </div>
</div>

<style>
  .settings {
    /* One width for every tab, the preview and its two panes included. */
    --column: 1200px;
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: 48px;
    padding: 0 1rem;
    border-bottom: 1px solid var(--bg-deep);
    flex: none;
  }
  h1 {
    margin: 0;
    font-size: 1rem;
    color: var(--text-strong);
  }
  .version {
    margin-left: auto;
    font-size: 0.8rem;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
    display: flex;
    gap: 0.75rem;
    white-space: nowrap;
  }
  .version > span {
    user-select: all;
  }
  /* As on the home page: a chevron in a 44px touch target. */
  .back {
    display: none;
    place-items: center;
    width: 44px;
    height: 44px;
    color: var(--text);
  }
  nav {
    display: flex;
    gap: 0.25rem;
    padding: 0.5rem max(1rem, calc((100% - var(--column)) / 2)) 0;
    border-bottom: 1px solid var(--border);
    overflow-x: auto;
    flex: none;
  }
  nav a {
    padding: 0.5rem 0.75rem;
    border-bottom: 2px solid transparent;
    color: var(--text-muted);
    font-weight: 500;
    white-space: nowrap;
  }
  nav a:hover {
    color: var(--text);
    text-decoration: none;
  }
  nav a.active {
    color: var(--text-strong);
    border-bottom-color: var(--accent);
  }
  .content {
    flex: 1;
    overflow-y: auto;
    padding: 1rem 1rem 3rem;
  }
  .content > :global(*) {
    max-width: var(--column);
    margin-inline: auto;
  }
  @media (max-width: 760px) {
    .back {
      display: grid;
      /* Its 44px box starts near the edge, as on the home page. */
      margin-left: -0.75rem;
    }
  }
</style>
