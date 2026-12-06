<script lang="ts">
  // The online demo's band, over the whole app: fictitious data, nothing
  // kept, and where to get the real thing.
  import Icon from "./Icon.svelte";
  import { t } from "../lib/i18n.svelte";
</script>

<div class="demo-bar" role="note">
  <span class="icon" aria-hidden="true"><Icon name="toneInfo" size={14} /></span>
  <span class="text">{t("demo.banner")}</span>
  <a href="https://github.com/Nyrrell/heraut#readme" target="_blank" rel="noopener"
    >{t("demo.install")}<Icon name="external" size={13} /></a
  >
</div>

<style>
  .demo-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    height: var(--demo-bar);
    padding: 0 14px;
    background: var(--bg-deep);
    border-bottom: 1px solid var(--border);
    color: var(--text-muted);
    font-size: 0.8125rem;
    white-space: nowrap;
  }
  .icon {
    display: grid;
    flex: none;
  }
  .text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  a {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex: none;
    margin-left: auto;
    color: var(--text);
    font-weight: 550;
  }
</style>
