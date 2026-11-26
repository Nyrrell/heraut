<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { effectiveMode, groups, totalUnread } from "../lib/model";
  import { cssColor } from "../lib/format";
  import { channelPath, settingsPath } from "../lib/router";
  import type { ChannelState } from "../lib/types";
  import { inApp } from "../lib/native";
  import Icon from "./Icon.svelte";
  import { swipe } from "../lib/swipe";

  const list = $derived(groups(app.state));
  const unread = $derived(totalUnread(app.state));
  let collapsed = $state<Record<number, boolean>>({});
  let confirmLogout = $state(false);

  function select(e: MouseEvent, ch: ChannelState) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return; // new tab
    e.preventDefault();
    app.go(ch.slug);
  }

  function openSettings(e: MouseEvent) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    app.goSettings("channels");
  }

  const linkLabel = { live: "Temps réel connecté", connecting: "Connexion…", offline: "Hors ligne, nouvel essai bientôt" };
</script>

<nav
  class="sidebar"
  aria-label="Salons"
  use:swipe={{
    dir: -1,
    enabled: () => !app.current && !app.route.settings && !!app.lastPath,
    onStart: () => (app.peek = true),
    onCommit: () => app.navigate(app.lastPath),
    onEnd: () => (app.peek = false),
  }}
>
  <header>
    <span class="brand"><img src="/favicon.svg" alt="" width="22" height="22" />Héraut</span>
    <span class="link {app.link}" title={linkLabel[app.link]}><span class="sr-only">{linkLabel[app.link]}</span></span>
    <button class="tool search" onclick={() => (app.searchOpen = true)} title="Rechercher (Ctrl+K)" aria-label="Rechercher">
      <Icon name="search" />
    </button>
    <button
      class="tool"
      onclick={() => app.readAll()}
      disabled={unread === 0}
      title="Tout marquer comme lu"
      aria-label="Tout marquer comme lu"
    >
      <Icon name="readAll" />
    </button>
  </header>

  <div class="channels">
    {#each list as g (g.category?.id ?? 0)}
      {#if g.category}
        {@const id = g.category.id}
        <button class="category" aria-expanded={!collapsed[id]} onclick={() => (collapsed[id] = !collapsed[id])}>
          <span class="chevron" aria-hidden="true">{collapsed[id] ? "▸" : "▾"}</span>{g.category.name}
        </button>
      {/if}
      {#each g.channels as ch (ch.id)}
        {@const mode = effectiveMode(app.state, ch)}
        {@const active = app.route.channel === ch.slug}
        {#if !(g.category && collapsed[g.category.id]) || active || (ch.unread > 0 && mode !== "mute")}
          <a
            href={channelPath(ch.slug)}
            class="channel"
            class:active
            class:muted={mode === "mute"}
            class:unread={ch.unread > 0 && mode !== "mute"}
            aria-current={active ? "page" : undefined}
            onclick={(e) => select(e, ch)}
          >
            <span class="icon" style:color={cssColor(ch.color, "var(--text-faint)")}>{ch.icon || "#"}</span>
            <span class="name">{ch.name}</span>
            {#if mode === "silent"}<span class="mode" title="Notifications silencieuses">🔕</span>{/if}
            {#if mode === "mute"}<span class="mode" title="Muet">✕</span>{/if}
            {#if ch.unread > 0 && mode !== "mute"}
              <span class="badge" aria-label="{ch.unread} non lus">{ch.unread > 99 ? "99+" : ch.unread}</span>
            {/if}
          </a>
        {/if}
      {/each}
    {/each}
  </div>

  <footer class:confirming={confirmLogout}>
    <span class="device" title="Cet appareil">{app.state.device?.name}</span>
    <a
      class="tool"
      class:active={!!app.route.settings}
      href={settingsPath("channels")}
      onclick={openSettings}
      title="Réglages : salons, tokens, appareils et notifications"
      aria-label="Réglages"
    >
      <Icon name="settings" />
    </a>
    <!-- In the Android app, the pairing is the session: unpairing is in the app's own screen. -->
    {#if !inApp}
    <button
      class="tool logout"
      onclick={() => (confirmLogout = !confirmLogout)}
      title="Déconnexion (ferme la session de cet appareil)"
      aria-label="Déconnexion"
      aria-expanded={confirmLogout}
    >
      <Icon name="logout" />
    </button>
    {#if confirmLogout}
      <div class="confirm" role="dialog" aria-label="Confirmer la déconnexion">
        <p>Fermer la session de cet appareil ?</p>
        <div class="confirm-actions">
          <button class="cancel" onclick={() => (confirmLogout = false)}>Annuler</button>
          <!-- svelte-ignore a11y_autofocus -->
          <button class="danger" onclick={() => app.logout()} autofocus>Se déconnecter</button>
        </div>
      </div>
    {/if}
    {/if}
  </footer>
</nav>

<svelte:window onkeydown={(e) => confirmLogout && e.key === "Escape" && (confirmLogout = false)} />

<style>
  .sidebar {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--bg-side);
    min-width: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 0.75rem 0 1rem;
    height: 48px;
    border-bottom: 1px solid var(--bg-deep);
    flex: none;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-weight: 700;
    color: var(--text-strong);
  }
  .brand img {
    border-radius: 5px;
  }
  .link {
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
  /* Icon buttons of the header and footer. */
  .tool {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 6px;
    color: var(--text-muted);
  }
  .tool:hover:not(:disabled),
  .tool.active {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .tool:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .search {
    margin-left: auto;
  }
  .tool.logout {
    color: var(--danger);
  }
  .tool.logout:hover,
  .confirming .tool.logout {
    background: color-mix(in srgb, var(--danger) 15%, transparent);
    color: var(--danger);
  }
  .confirm {
    position: absolute;
    right: 0.5rem;
    bottom: calc(100% + 0.4rem);
    z-index: 5;
    width: max-content;
    max-width: calc(var(--side-width) - 1rem);
    padding: 0.75rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-side);
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.3);
    color: var(--text);
  }
  .confirm p {
    margin: 0 0 0.6rem;
  }
  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.4rem;
  }
  .confirm-actions button {
    padding: 0.35rem 0.7rem;
    border-radius: 5px;
    font-weight: 500;
  }
  .confirm-actions .cancel {
    color: var(--text-muted);
  }
  .confirm-actions .cancel:hover {
    background: var(--bg-hover);
    color: var(--text);
  }
  .confirm-actions .danger {
    background: var(--danger);
    color: #fff;
  }
  .channels {
    flex: 1;
    overflow-y: auto;
    padding: 0.5rem;
  }
  .category {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    width: 100%;
    margin-top: 1rem;
    padding: 0.25rem;
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.02em;
    color: var(--text-muted);
    text-align: left;
  }
  .category:hover {
    color: var(--text);
  }
  .chevron {
    display: inline-block;
    width: 0.9em;
  }
  .channel {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.4rem 0.5rem;
    margin: 1px 0;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .channel:hover {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .channel.active {
    background: var(--bg-active);
    color: var(--text-strong);
  }
  .channel.unread {
    color: var(--text-strong);
    font-weight: 600;
  }
  .channel.muted {
    opacity: 0.5;
  }
  .icon {
    flex: none;
    width: 1.25rem;
    text-align: center;
    font-weight: 700;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mode {
    font-size: 0.75rem;
  }
  .badge {
    min-width: 1.25rem;
    padding: 0 0.35rem;
    border-radius: 999px;
    background: var(--danger);
    color: #fff;
    font-size: 0.75rem;
    font-weight: 700;
    line-height: 1.25rem;
    text-align: center;
  }
  footer {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.4rem 0.5rem 0.4rem 1rem;
    background: var(--bg-deep);
    font-size: 0.85rem;
    flex: none;
  }
  .device {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-muted);
  }
</style>
