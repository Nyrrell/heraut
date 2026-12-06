<script lang="ts">
  // The online demo's invitation, once per visit: after five minutes spent
  // on the demo (tab visible), a toast like "new version" points to the
  // project. Closed or followed, it does not come back in this tab.
  // ?invite shows it after a few seconds (to check it).
  import { onMount } from "svelte";
  import Icon from "./Icon.svelte";
  import { t } from "../lib/i18n.svelte";

  const SHOWN = "heraut.demo.invited";
  const AFTER = new URLSearchParams(location.search).has("invite") ? 3 : 300; // seconds

  let open = $state(false);

  function seen(): boolean {
    try {
      return sessionStorage.getItem(SHOWN) === "1";
    } catch {
      return false;
    }
  }
  function remember(): void {
    try {
      sessionStorage.setItem(SHOWN, "1");
    } catch {
      // not remembered: it may come back after a reload
    }
  }

  onMount(() => {
    if (seen()) return;
    let spent = 0;
    const tick = setInterval(() => {
      if (document.visibilityState !== "visible") return;
      if (++spent < AFTER) return;
      clearInterval(tick);
      open = true;
      remember();
    }, 1000);
    return () => clearInterval(tick);
  });
</script>

{#if open}
  <div class="invite" role="status">
    <span class="invite-icon"><Icon name="download" size={16} /></span>
    <span>{t("demo.invite")}</span>
    <a class="go" href="https://github.com/Nyrrell/heraut#readme" target="_blank" rel="noopener" onclick={() => (open = false)}
      >{t("demo.invite.link")}<Icon name="external" size={13} /></a
    >
    <button class="dismiss" onclick={() => (open = false)} aria-label={t("common.close")} title={t("common.close")}
      ><Icon name="close" size={16} /></button
    >
  </div>
{/if}

<style>
  /* The look of the "new version" toast (App.svelte). */
  .invite {
    position: fixed;
    bottom: calc(16px + env(safe-area-inset-bottom, 0px));
    left: 50%;
    transform: translateX(-50%);
    z-index: 50;
    display: flex;
    align-items: center;
    gap: 10px;
    width: max-content;
    max-width: calc(100% - 32px);
    padding: 6px 6px 6px 12px;
    border-radius: 12px;
    background: var(--bg-over);
    color: var(--text);
    border: 1px solid var(--border-over);
    font-size: 0.875rem;
    box-shadow: var(--shadow-over);
  }
  .invite-icon {
    display: grid;
    place-items: center;
    color: var(--ok);
  }
  .go {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 12px;
    border-radius: 8px;
    background: var(--accent);
    color: var(--accent-text);
    font-weight: 600;
    text-decoration: none;
  }
  .dismiss {
    flex: none;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 8px;
    background: transparent;
    color: var(--text-muted);
    cursor: pointer;
  }
  .dismiss:hover {
    color: var(--text-strong);
  }
</style>
