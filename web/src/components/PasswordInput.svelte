<script lang="ts">
  // A password field with a button that shows what was typed.
  import Icon from "./Icon.svelte";
  import { t } from "../lib/i18n.svelte";

  let {
    value = $bindable(""),
    label,
    autocomplete = "current-password",
    autofocus = false,
  }: { value?: string; label: string; autocomplete?: "current-password" | "new-password"; autofocus?: boolean } = $props();
  let shown = $state(false);
</script>

<span class="pw">
  <!-- svelte-ignore a11y_autofocus -->
  <input
    type={shown ? "text" : "password"}
    bind:value
    aria-label={label}
    placeholder={label}
    {autocomplete}
    {autofocus}
    maxlength="256"
    required
  />
  <button
    type="button"
    class="eye"
    aria-label={shown ? t("password.hide") : t("password.show")}
    title={shown ? t("password.hide") : t("password.show")}
    onclick={() => (shown = !shown)}
  >
    <Icon name={shown ? "eyeOff" : "eye"} size={16} />
  </button>
</span>

<style>
  .pw {
    position: relative;
    display: flex;
    min-width: 0;
  }
  .pw input {
    flex: 1;
    padding-right: 2.2rem;
  }
  .eye {
    position: absolute;
    right: 0.2rem;
    top: 50%;
    transform: translateY(-50%);
    display: inline-flex;
    padding: 0.3rem;
    border-radius: 4px;
    color: var(--text-muted);
  }
  .eye:hover {
    color: var(--text);
    background: var(--bg-hover);
  }
</style>
