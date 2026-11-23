<script lang="ts">
  import { app } from "../lib/app.svelte";
  import { effectiveMode, groups, totalUnread } from "../lib/model";
  import { cssColor } from "../lib/format";
  import { channelPath, settingsPath } from "../lib/router";
  import type { ChannelState } from "../lib/types";

  const list = $derived(groups(app.state));
  const unread = $derived(totalUnread(app.state));
  let collapsed = $state<Record<number, boolean>>({});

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

<nav class="sidebar" aria-label="Salons">
  <header>
    <span class="brand">Héraut</span>
    <span class="link {app.link}" title={linkLabel[app.link]}><span class="sr-only">{linkLabel[app.link]}</span></span>
    <button class="read-all" onclick={() => app.readAll()} disabled={unread === 0} title="Tout marquer comme lu">
      Tout lu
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

  <footer>
    <span class="device" title="Cet appareil">{app.state.device?.name}</span>
    <a
      class="settings"
      class:active={!!app.route.settings}
      href={settingsPath("channels")}
      onclick={openSettings}
      title="Salons, tokens, appareils et notifications">Réglages</a
    >
    <button class="logout" onclick={() => app.logout()} title="Fermer la session de cet appareil">Déconnexion</button>
  </footer>
</nav>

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
    font-weight: 700;
    color: var(--text-strong);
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
  .read-all {
    margin-left: auto;
    font-size: 0.8rem;
    color: var(--text-muted);
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
  }
  .read-all:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text);
  }
  .read-all:disabled {
    opacity: 0.4;
    cursor: default;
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
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem 0.75rem;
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
  .settings {
    color: var(--text-muted);
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
  }
  .settings:hover,
  .settings.active {
    background: var(--bg-hover);
    color: var(--text);
    text-decoration: none;
  }
  .logout {
    color: var(--text-muted);
    padding: 0.25rem 0.5rem;
    border-radius: 4px;
  }
  .logout:hover {
    background: var(--bg-hover);
    color: var(--danger);
  }
</style>
