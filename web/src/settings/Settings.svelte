<script lang="ts">
  // The settings: one section at a time, its name as the page's title.
  // On a phone, "/settings" lists the sections (SettingsNav), each opening
  // its own screen; on a computer the sections are in the left column.
  import { app } from "../lib/app.svelte";
  import { SETTINGS_PATH, type SettingsTab } from "../lib/router";
  import { PHONE } from "../lib/swipe";
  import Icon from "../components/Icon.svelte";
  import SettingsNav from "./SettingsNav.svelte";
  import ChannelsTab from "./ChannelsTab.svelte";
  import DevicesTab from "./DevicesTab.svelte";
  import NotificationsTab from "./NotificationsTab.svelte";
  import TokensTab from "./TokensTab.svelte";
  import PreviewTab from "./PreviewTab.svelte";
  import AppTab from "./AppTab.svelte";
  import AppearanceTab from "./AppearanceTab.svelte";
  import { appSettings } from "../lib/native";
  import { t } from "../lib/i18n.svelte";

  let { tab }: { tab: SettingsTab } = $props();

  let phone = $state(matchMedia(PHONE).matches);
  $effect(() => {
    const mq = matchMedia(PHONE);
    const on = () => (phone = mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  });
  // The list of sections: "/settings" on a phone.
  const menu = $derived(phone && app.route.settingsRoot);

  function back() {
    if (menu || !phone) app.go(null);
    else app.navigate(SETTINGS_PATH);
  }
</script>

<div class="settings" class:wide={tab === "preview"}>
  <header>
    <button class="back" onclick={back} aria-label={menu ? t("settings.back") : t("settings.title")}><Icon name="back" size={22} /></button>
    <h1>{menu ? t("settings.title") : t(`settings.tab.${tab}`)}</h1>
  </header>
  {#if menu}
    <SettingsNav variant="list" />
  {:else}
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
  {/if}
</div>

<style>
  .settings {
    /* Most sections read best narrow; the preview's two panes need room. */
    --column: 760px;
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .settings.wide {
    --column: 1200px;
  }
  /* On a computer, the section's name in large type over its column. */
  header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 28px max(32px, calc((100% - var(--column)) / 2)) 0;
    flex: none;
  }
  h1 {
    margin: 0;
    font-size: 1.75rem;
    line-height: 2.125rem;
    font-weight: 700;
    color: var(--text-strong);
  }
  .back {
    display: none;
    place-items: center;
    flex: none;
    width: 44px;
    height: 44px;
    border-radius: 10px;
    color: var(--text);
  }
  .content {
    flex: 1;
    overflow-y: auto;
    padding: 20px max(32px, calc((100% - var(--column)) / 2)) 48px;
  }
  @media (max-width: 760px) {
    /* A bar like the channel's: back, the section's name. */
    header {
      gap: 2px;
      height: 60px;
      padding: 0 4px;
      background: var(--bg-side);
    }
    .back {
      display: grid;
    }
    h1 {
      font-size: 1rem;
      line-height: 1.375rem;
    }
    .content {
      padding: 16px 12px 32px;
    }
  }
</style>
