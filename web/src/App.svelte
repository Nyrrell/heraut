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
  import EmptyState from "./components/EmptyState.svelte";
  import DemoBanner from "./components/DemoBanner.svelte";
  import DemoInvite from "./components/DemoInvite.svelte";
  import { DEMO } from "./lib/demo";
  import { swipe } from "./lib/swipe";
  import { channelPath, HOME_PATH, itemPath, NEW_ITEM, parseRoute } from "./lib/router";
  import { channelColor } from "./lib/format";
  import { t, tParts } from "./lib/i18n.svelte";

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
            : err instanceof ApiError && err.code === "password_suspended"
              ? t("login.suspended")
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
  // shown (its thread too, not the message a link pointed to), or the
  // home page, also when nothing was open yet.
  $effect(() => {
    const r = app.route;
    if (r.channel && current) app.lastPath = r.thread ? location.pathname : channelPath(r.channel);
    else if (r.home) app.lastPath = HOME_PATH;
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
  function go(e: MouseEvent, path: string) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.navigate(path);
  }
</script>

<svelte:window onkeydown={onKey} />

{#snippet logo(size: number)}
  <!-- The pennant of web/icons, its H cut out. -->
  <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true"
    ><path
      fill="var(--logo)"
      fill-rule="evenodd"
      d="M16 12H48V52L40 45 32 52 24 45 16 52ZM23.75 20.75H28.25V29.75H35.75V20.75H40.25V43.25H35.75V34.25H28.25V43.25H23.75Z"
    /></svg
  >
{/snippet}

{#if app.phase === "loading"}
  <div class="center loading" role="status">
    {@render logo(40)}
    <p class="muted">{t("common.loading")}</p>
  </div>
{:else if app.phase === "login"}
  <div class="center gate">
    <div class="card">
      <div class="brand">{@render logo(36)}<h1>Héraut</h1></div>
      {#if inApp}
        <!-- The app is asked for a new session (app.svelte.ts), then reloads. -->
        <p class="muted">{t("login.reconnecting")}</p>
        <button class="btn primary wide" onclick={() => window.HerautApp?.openSettings()}>{t("login.appSettings")}</button>
      {:else}
        <p class="muted">{t("login.noSession")}</p>
        {#if login.password}
          <form class="pw-login" onsubmit={passwordLogin}>
            <PasswordInput bind:value={pw} label={t("login.password")} autofocus />
            {#if pwError}<p class="form-error" role="alert"><Icon name="toneError" size={16} />{pwError}</p>{/if}
            <button class="btn primary wide" type="submit" disabled={pwBusy}>{t("login.do")}</button>
          </form>
          {#if login.oidc}
            <div class="or"><span>{t("login.or")}</span></div>
            <a class="btn wide" href={LOGIN_URL}>{oidcLabel}</a>
          {/if}
        {:else}
          <a class="btn primary wide" href={LOGIN_URL}>{oidcLabel}</a>
        {/if}
      {/if}
    </div>
    <!-- The server this page talks to: it answered, so it is reachable. -->
    <p class="host"><span class="host-dot" role="img" aria-label={t("login.reachable")}></span>{location.host}</p>
  </div>
{:else if app.phase === "error"}
  <div class="center gate">
    <div class="card">
      <div class="brand">{@render logo(36)}<h1>Héraut</h1></div>
      <p class="error-title"><Icon name="toneError" size={18} />{t("error.title")}</p>
      <p class="muted">{app.error}</p>
      <button class="btn primary wide" onclick={() => location.reload()}>{t("common.reload")}</button>
    </div>
  </div>
{:else}
  {#if DEMO}<DemoBanner />{/if}
  <div class="layout" class:demo={DEMO} class:in-settings={!!app.route.settings} class:has-channel={!!current || !!app.route.settings || app.route.home} class:peek={app.peek}>
    <!-- On a computer, the settings put their sections in place of the
         channel list; a phone keeps the list, under a swipe back. -->
    {#if app.route.settings}<SettingsNav />{/if}
    <Sidebar />
    <main
      class:offline={app.link === "offline"}
      use:swipe={{
        dir: 1,
        enabled: () => (!!current || !!app.route.settings || app.route.home) && !app.route.thread,
        onStart: () => (app.peek = true),
        onCommit: () => app.go(null),
        onEnd: () => (app.peek = false),
      }}
    >
      <!-- Over the content, which stays readable under it. -->
      {#if app.link === "offline"}
        <div class="offline-bar" role="status">
          <Icon name="toneWarning" size={16} />
          <span>{t("app.offline.banner")}</span>
          <button class="btn small" onclick={() => app.retryNow()}>{t("app.retry")}</button>
        </div>
      {/if}
      {#if app.route.settings}
        <Settings tab={app.route.settings} />
      {:else if current}
        {#key current.id}
          <ChannelView channel={current} />
        {/key}
      {:else if app.route.channel}
        <div class="center">
          <EmptyState title={t("app.noSuchChannel")}>
            {#snippet icon()}<Icon name="hash" size={22} />{/snippet}
            {#snippet hint()}{t("app.noSuchChannel.hint")}{/snippet}
            {#snippet action()}<a class="btn" href={HOME_PATH} onclick={(e) => go(e, HOME_PATH)}>{t("app.backHome")}</a>{/snippet}
          </EmptyState>
        </div>
      {:else if app.peek && lastChannel}
        <!-- Swiping from the list: the channel it goes back to. -->
        <div class="peek-pane">
          <div class="peek-head">
            <span style:color={channelColor(lastChannel.color)}><IconGlyph icon={lastChannel.icon} fallback="#" /></span>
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
          <EmptyState title={t("app.noChannel")}>
            {#snippet icon()}<Icon name="hash" size={22} />{/snippet}
            {#snippet hint()}{t("app.noChannel.hint")}{/snippet}
            {#snippet action()}
              <a class="btn primary" href={itemPath("channels", NEW_ITEM)} onclick={(e) => go(e, itemPath("channels", NEW_ITEM))}
                ><Icon name="plus" size={16} />{t("sidebar.menu.newChannel")}</a
              >
            {/snippet}
          </EmptyState>
        </div>
      {/if}
    </main>
  </div>
  {#if app.searchOpen}
    <Search />
  {/if}
  {#if DEMO}<DemoInvite />{/if}
  {#if app.updateAvailable}
    <div class="update" role="status">
      <span class="update-icon"><Icon name="download" size={16} /></span>
      <span>
        {#if app.serverVersion}
          {@const [before, after] = tParts("app.newVersion.named", "version")}{before}<strong>{app.serverVersion}</strong>{after}
        {:else}{t("app.newVersion")}{/if}
      </span>
      <button class="reload" onclick={() => location.reload()}>{t("common.reload")}</button>
      <button class="dismiss" onclick={() => (app.updateAvailable = false)} aria-label={t("app.later")} title={t("app.later")}
        ><Icon name="close" size={16} /></button
      >
    </div>
  {/if}

{/if}

<style>
  /* A new server: a small panel at the bottom, until reloaded or put off. */
  .update {
    position: fixed;
    bottom: calc(16px + env(safe-area-inset-bottom, 0px));
    left: 50%;
    transform: translateX(-50%);
    z-index: 50;
    display: flex;
    align-items: center;
    gap: 10px;
    max-width: calc(100% - 32px);
    padding: 6px 6px 6px 12px;
    border-radius: 12px;
    background: var(--bg-over);
    color: var(--text);
    border: 1px solid var(--border-over);
    font-size: 0.875rem;
    box-shadow: var(--shadow-over);
  }
  .update strong {
    color: var(--text-strong);
    font-weight: 600;
  }
  .update-icon {
    display: grid;
    place-items: center;
    color: var(--ok);
  }
  .update button {
    flex: none;
    border: 0;
    border-radius: 8px;
    font: inherit;
    cursor: pointer;
  }
  .reload {
    height: 30px;
    padding: 0 12px;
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
  /* Offline: a band over the content, which stays readable under it. */
  main.offline {
    display: flex;
    flex-direction: column;
  }
  main.offline > :global(:not(.offline-bar)) {
    flex: 1 1 0;
    min-height: 0;
  }
  .offline-bar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 12px 8px 16px;
    border-bottom: 1px solid color-mix(in srgb, var(--warn) 35%, transparent);
    background: color-mix(in srgb, var(--warn) 12%, var(--bg));
    color: var(--warn-strong);
    font-size: 0.8125rem;
  }
  .offline-bar span {
    flex: 1;
    min-width: 0;
    color: var(--text);
  }
  .loading {
    gap: 12px;
    align-content: center;
  }
  .loading p {
    margin: 0;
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
  /* The online demo's band takes its height (DemoBanner). */
  .layout.demo {
    height: calc(100vh - var(--demo-bar));
    height: calc(100dvh - var(--demo-bar));
  }
  :global(:root) {
    --demo-bar: 30px;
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
  /* Login and fatal error: a card in the middle, the server under it. */
  .gate {
    align-content: center;
    gap: 16px;
    background: var(--bg);
  }
  .card {
    width: min(100%, 24rem);
    padding: 32px;
    border: 1px solid var(--border);
    border-radius: 16px;
    background: var(--bg-raised);
    text-align: left;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }
  h1 {
    margin: 0;
    color: var(--text-strong);
    font-size: 1.5rem;
    line-height: 2rem;
  }
  .muted {
    margin: 0;
    color: var(--text-muted);
  }
  .error-title {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 16px 0 4px;
    font-weight: 600;
    color: var(--danger);
  }
  .wide {
    width: 100%;
    height: 40px;
    justify-content: center;
    margin-top: 20px;
  }
  .pw-login {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-top: 20px;
  }
  .pw-login .wide {
    margin-top: 8px;
  }
  .pw-login .form-error {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
  }
  .or {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 20px 0 0;
    color: var(--text-muted);
    font-size: 0.8125rem;
  }
  .or::before,
  .or::after {
    content: "";
    flex: 1;
    border-top: 1px solid var(--border);
  }
  .or + .wide {
    margin-top: 16px;
  }
  .host {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    margin: 0;
    font-size: 0.8125rem;
    color: var(--text-muted);
  }
  .host-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok);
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
    /* The channel's margins on a phone. */
    padding: 0 12px 24px;
    pointer-events: none;
    /* The messages take their narrow layout from this width, as in the
       channel (MessageItem's container queries). */
    container-type: inline-size;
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
