<script lang="ts">
  import { onMount } from "svelte";
  import { app } from "./lib/app.svelte";
  import { channelBySlug, threads, totalUnread } from "./lib/model";
  import { api, ApiError, LOGIN_URL } from "./lib/api";
  import { inApp } from "./lib/native";
  import Sidebar from "./components/Sidebar.svelte";
  import ChannelView from "./components/ChannelView.svelte";
  import Settings from "./settings/Settings.svelte";
  import SettingsNav from "./settings/SettingsNav.svelte";
  import Search from "./components/Search.svelte";
  import Icon from "./components/Icon.svelte";
  import PasswordInput from "./components/PasswordInput.svelte";
  import IconGlyph from "./components/IconGlyph.svelte";
  import MessageItem from "./components/MessageItem.svelte";
  import Home from "./components/Home.svelte";
  import { swipe } from "./lib/swipe";
  import { channelPath, parseRoute } from "./lib/router";
  import { cssColor } from "./lib/format";
  import { t } from "./lib/i18n.svelte";

  // How to log in. With a password set, its form comes first and OIDC
  // second. The OIDC button names the identity provider when the server
  // gives its name ("Log in with Authelia"); unnamed, it says "Log in",
  // or "Log in with OIDC" under the form. Until the server answers (or if
  // it does not), the OIDC button alone, as before passwords.
  let login = $state({ name: "", oidc: true, password: false });
  let pw = $state("");
  let pwError = $state("");
  let pwBusy = $state(false);
  $effect(() => {
    if (app.phase !== "login" || inApp) return;
    api
      .provider()
      .then((p) => (login = p))
      .catch(() => {});
  });
  const oidcLabel = $derived(
    login.name ? t("login.with", { provider: login.name }) : login.password ? t("login.withOidc") : t("login.do"),
  );

  async function passwordLogin(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    pwBusy = true;
    try {
      await api.passwordLogin(pw);
      pw = "";
      pwError = "";
      await app.loggedIn();
    } catch (err) {
      pwError =
        err instanceof ApiError && err.code === "wrong_password"
          ? t("login.wrongPassword")
          : err instanceof ApiError && err.code === "too_many_attempts"
            ? t("login.tooMany")
            : err instanceof Error
              ? err.message
              : String(err);
    } finally {
      pwBusy = false;
    }
  }

  onMount(() => {
    void app.start();
  });

  // Ctrl+K (⌘K) or "/" opens the search, except while typing.
  function onKey(e: KeyboardEvent): void {
    if (app.phase !== "ready" || app.searchOpen) return;
    const t = e.target as HTMLElement | null;
    const typing = !!t && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName));
    if (((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") || (e.key === "/" && !typing && !e.ctrlKey && !e.metaKey)) {
      e.preventDefault();
      app.openSearch();
    }
  }

  const unread = $derived(totalUnread(app.state));
  const current = $derived(app.current);

  // Where a swipe from the channel list goes back to: the last channel
  // shown (its thread too, not the message a link pointed to).
  $effect(() => {
    const r = app.route;
    if (r.channel && current) app.lastPath = r.thread ? location.pathname : channelPath(r.channel);
  });
  const lastChannel = $derived.by(() => {
    const slug = parseRoute(app.lastPath).channel;
    return slug ? channelBySlug(app.state, slug) : undefined;
  });
  // Its latest messages already loaded, shown while it comes back.
  const lastMessages = $derived.by(() => {
    const cm = lastChannel && app.peek ? app.state.messages[lastChannel.id] : undefined;
    return cm ? threads(cm.messages).slice(-15) : [];
  });

  $effect(() => {
    const name = current
      ? current.name + " · Héraut"
      : app.route.settings
        ? t("settings.title") + " · Héraut"
        : app.route.home
          ? t("sidebar.home") + " · Héraut"
          : "Héraut";
    document.title = unread > 0 ? `(${unread}) ${name}` : name;
  });
</script>

<svelte:window onkeydown={onKey} />

{#if app.phase === "loading"}
  <div class="center"><p class="muted">{t("common.loading")}</p></div>
{:else if app.phase === "login"}
  <div class="center">
    <div class="card">
      <h1>Héraut</h1>
      {#if inApp}
        <!-- The app is asked for a new session (app.svelte.ts), then reloads. -->
        <p class="muted">{t("login.reconnecting")}</p>
        <button class="button" onclick={() => window.HerautApp?.openSettings()}>{t("login.appSettings")}</button>
      {:else}
        <p class="muted">{t("login.noSession")}</p>
        {#if login.password}
          <form class="pw-login" onsubmit={passwordLogin}>
            <PasswordInput bind:value={pw} label={t("login.password")} autofocus />
            {#if pwError}<p class="form-error" role="alert">{pwError}</p>{/if}
            <button class="button" type="submit" disabled={pwBusy}>{t("login.do")}</button>
          </form>
          {#if login.oidc}
            <div class="or"><span>{t("login.or")}</span></div>
            <a class="button secondary" href={LOGIN_URL}>{oidcLabel}</a>
          {/if}
        {:else}
          <a class="button" href={LOGIN_URL}>{oidcLabel}</a>
        {/if}
      {/if}
    </div>
  </div>
{:else if app.phase === "error"}
  <div class="center">
    <div class="card">
      <h1>{t("error.title")}</h1>
      <p class="muted">{app.error}</p>
      <button class="button" onclick={() => location.reload()}>{t("common.reload")}</button>
    </div>
  </div>
{:else}
  <div class="layout" class:in-settings={!!app.route.settings} class:has-channel={!!current || !!app.route.settings || app.route.home} class:peek={app.peek}>
    <!-- On a computer, the settings put their sections in place of the
         channel list; a phone keeps the list, under a swipe back. -->
    {#if app.route.settings}<SettingsNav />{/if}
    <Sidebar />
    <main
      use:swipe={{
        dir: 1,
        enabled: () => (!!current || !!app.route.settings || app.route.home) && !app.route.thread,
        onStart: () => (app.peek = true),
        onCommit: () => app.go(null),
        onEnd: () => (app.peek = false),
      }}
    >
      {#if app.route.settings}
        <Settings tab={app.route.settings} />
      {:else if current}
        {#key current.id}
          <ChannelView channel={current} />
        {/key}
      {:else if app.route.channel}
        <div class="center"><p class="muted">{t("app.noSuchChannel")}</p></div>
      {:else if app.peek && lastChannel}
        <!-- Swiping from the list: the channel it goes back to. -->
        <div class="peek-pane">
          <div class="peek-head">
            <span style:color={cssColor(lastChannel.color, "var(--text-faint)")}><IconGlyph icon={lastChannel.icon} fallback="#" /></span>
            {lastChannel.name}
          </div>
          <div class="peek-list">
            {#each lastMessages as item (item.message.id)}<MessageItem message={item.message} />{/each}
          </div>
        </div>
      {:else if app.state.channels.length > 0}
        <!-- "/" on a computer, "/accueil" everywhere. -->
        <Home />
      {:else}
        <div class="center empty">
          <p class="muted">{t("app.noChannel")}</p>
        </div>
      {/if}
    </main>
  </div>
  {#if app.searchOpen}
    <Search />
  {/if}
  {#if app.updateAvailable}
    <div class="update" role="status">
      {t("app.newVersion")}
      <button class="reload" onclick={() => location.reload()}>{t("common.reload")}</button>
      <button class="dismiss" onclick={() => (app.updateAvailable = false)} aria-label={t("app.later")} title={t("app.later")}
        ><Icon name="close" size={16} /></button
      >
    </div>
  {/if}
  {#if app.cached}
    <div class="cached" role="status">{t("app.cached")}</div>
  {/if}
{/if}

<style>
  .update {
    position: fixed;
    bottom: calc(12px + env(safe-area-inset-bottom, 0px));
    left: 50%;
    transform: translateX(-50%);
    z-index: 50;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    max-width: calc(100% - 32px);
    padding: 6px 6px 6px 14px;
    border-radius: var(--radius);
    background: var(--bg-deep);
    color: var(--text-strong);
    border: 1px solid var(--border);
    font-size: 0.9rem;
    white-space: nowrap;
    box-shadow: 0 4px 16px rgb(0 0 0 / 0.3);
  }
  .update button {
    border: 0;
    border-radius: 6px;
    font: inherit;
    cursor: pointer;
  }
  .reload {
    padding: 4px 12px;
    background: var(--accent);
    color: var(--accent-text);
    font-weight: 600;
  }
  .dismiss {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    background: transparent;
    color: var(--text-muted);
  }
  .dismiss:hover {
    color: var(--text-strong);
  }
  .cached {
    position: fixed;
    bottom: 12px;
    left: 50%;
    transform: translateX(-50%);
    max-width: calc(100% - 32px);
    padding: 6px 12px;
    border-radius: var(--radius);
    background: var(--warn);
    color: var(--on-warn);
    font-size: 0.85rem;
    box-shadow: 0 2px 8px rgb(0 0 0 / 0.3);
  }
  /* The window never scrolls: each pane scrolls inside, so the sidebar
     stays in place. dvh: the visible height on phones (browser bars). */
  .layout {
    display: grid;
    grid-template-columns: var(--side-width) minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
    height: 100vh;
    height: 100dvh;
    overflow: hidden;
  }
  .layout > :global(.sidebar),
  .layout > :global(.settings-nav.side) {
    min-height: 0;
  }
  @media (min-width: 761px) {
    .layout.in-settings > :global(.sidebar) {
      display: none;
    }
  }
  main {
    min-width: 0;
    min-height: 0;
    height: 100%;
    overflow: hidden;
    background: var(--bg);
  }
  .center {
    display: grid;
    place-items: center;
    height: 100%;
    padding: 1rem;
    text-align: center;
  }
  .card {
    background: var(--bg-side);
    border-radius: var(--radius);
    padding: 2rem 2.5rem;
    max-width: 26rem;
  }
  h1 {
    margin: 0 0 0.5rem;
    color: var(--text-strong);
    font-size: 1.4rem;
  }
  .muted {
    color: var(--text-muted);
  }
  .button {
    display: inline-block;
    margin-top: 0.75rem;
    padding: 0.6rem 1.1rem;
    border-radius: 6px;
    background: var(--accent);
    color: var(--accent-text);
    font-weight: 600;
  }
  .button:hover {
    text-decoration: none;
    filter: brightness(1.1);
  }
  .button.secondary {
    background: var(--bg-active);
    color: var(--text-strong);
    font-weight: 500;
  }
  .pw-login {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-top: 1rem;
    text-align: left;
  }
  .pw-login .button {
    margin-top: 0.25rem;
  }
  .pw-login .form-error {
    margin: 0;
  }
  .or {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin: 1rem 0 0.25rem;
    color: var(--text-muted);
    font-size: 0.85rem;
  }
  .or::before,
  .or::after {
    content: "";
    flex: 1;
    border-top: 1px solid var(--border);
  }

  .peek-pane {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .peek-list {
    flex: 1;
    min-height: 0;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    padding-bottom: 1.5rem;
    pointer-events: none;
  }
  .peek-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: 48px;
    padding: 0 1rem;
    border-bottom: 1px solid var(--bg-deep);
    font-weight: 700;
    color: var(--text-strong);
  }

  /* Phone: one pane at a time. */
  @media (max-width: 760px) {
    .layout {
      position: relative;
      grid-template-columns: 1fr;
    }
    .layout :global(.sidebar) {
      display: flex;
    }
    .layout > :global(.settings-nav.side) {
      display: none;
    }
    .layout.has-channel :global(.sidebar),
    .layout:not(.has-channel) main {
      display: none;
    }
    /* While swiping, the hidden pane shows beneath the one that moves. */
    .layout.peek :global(.sidebar),
    .layout.peek main {
      grid-area: 1 / 1;
      position: relative;
      z-index: 0;
    }
    .layout.peek.has-channel :global(.sidebar) {
      display: flex;
    }
    .layout.peek:not(.has-channel) main {
      display: block;
    }
    /* The pane on top: the channel, leaving it or coming back over the
       list. */
    .layout.peek main {
      z-index: 1;
      box-shadow: 0 0 16px rgb(0 0 0 / 0.4);
    }
  }
</style>
