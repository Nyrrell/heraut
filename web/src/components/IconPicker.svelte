<script lang="ts">
  // The icon field of a channel or a category, or the default avatar of a
  // token: a button that opens a grid of common icons, a field for any
  // icon name (mdi-…, si-…, sh-…, dashboard-icons), an emoji or text (an
  // avatar: 1-2 letters or an image URL), with a preview, and "Aucune".
  // The server checks the name when the form is saved.
  import IconGlyph from "./IconGlyph.svelte";
  import Portal from "./Portal.svelte";
  import Icon from "./Icon.svelte";
  import { api, errorText } from "../lib/api";
  import { ICON_GRID, ICON_SETS, iconKey, iconURL, parseIcon, probeIcon } from "../lib/icons";
  import { t } from "../lib/i18n.svelte";

  let {
    value = $bindable(""),
    fallback = "#",
    compact = false,
    label = t("common.icon"),
    avatar = false,
  }: {
    value: string;
    // What the sidebar shows without an icon.
    fallback?: string;
    // Only the icon in the button (a row of the settings).
    compact?: boolean;
    label?: string;
    // The avatar of messages: no free text, but 1-2 letters or an image URL.
    avatar?: boolean;
  } = $props();

  const isURL = (v: string) => /^https?:\/\//i.test(v);

  const GRID_NAMES = new Set(ICON_GRID.map(([n]) => n));

  let open = $state(false);
  let button = $state<HTMLButtonElement>();
  let panel = $state<HTMLDivElement>();
  let text = $state("");
  let pos = $state({ top: 0, left: 0 });
  // What is typed: nothing yet; an icon name being checked, found or not;
  // text shown as is (an emoji); an image URL; or something refused.
  let status = $state<"checking" | "ok" | "unknown" | "text" | "url" | "invalid" | null>(null);

  const typed = $derived(text.trim());
  const typedRef = $derived(parseIcon(typed));
  // An image URL (avatar): the server downloads it as for a message, and
  // its copy is shown; or why it is refused.
  let urlPath = $state("");
  let urlError = $state("");
  let valuePath = $state("");
  const blocked = $derived(!typed || status === "unknown" || status === "checking" || status === "invalid");

  function toggle() {
    if (open) {
      open = false;
      return;
    }
    // A value outside the grid is shown in the field, to change it.
    text = value && !GRID_NAMES.has(value) ? value : "";
    place();
    open = true;
  }

  // Fixed under the button (or above it, near the bottom of the screen):
  // a dialog around it may scroll or clip.
  function place() {
    if (!button) return;
    const r = button.getBoundingClientRect();
    const width = Math.min(360, window.innerWidth - 16);
    const height = 370;
    const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8));
    const below = r.bottom + 6;
    const top = below + height > window.innerHeight && r.top - 6 - height > 8 ? r.top - 6 - height : below;
    pos = { top, left };
  }

  function choose(v: string) {
    value = v;
    open = false;
    button?.focus();
  }

  function submitTyped() {
    if (!typed) return;
    if (blocked) return;
    choose(typedRef ? iconKey(typedRef) : typed);
  }

  $effect(() => {
    if (!typed) {
      status = null;
      return;
    }
    if (!typedRef) {
      if (isURL(typed) && avatar) return checkURL(typed);
      if (isURL(typed)) status = "invalid";
      else if (/\s/.test(typed)) status = avatar ? "invalid" : "text";
      // Letters or digits: 2 at most in an avatar (like the server).
      else if (avatar && /^[\p{L}\p{N}]+$/u.test(typed) && [...typed].length > 2) status = "invalid";
      else status = "text";
      return;
    }
    status = "checking";
    let live = true;
    const t = setTimeout(() => {
      probeIcon(iconURL(typedRef)).then((ok) => {
        if (live) status = ok ? "ok" : "unknown";
      });
    }, 600);
    return () => {
      live = false;
      clearTimeout(t);
    };
  });

  function checkURL(url: string) {
    status = "checking";
    urlPath = "";
    urlError = "";
    let live = true;
    const t = setTimeout(() => {
      api.checkImage(url).then(
        (r) => {
          if (!live) return;
          urlPath = r.path;
          status = "url";
        },
        (e) => {
          if (!live) return;
          urlError = errorText(e);
          status = "invalid";
        },
      );
    }, 600);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }

  // The saved image, for the button.
  $effect(() => {
    valuePath = "";
    if (!avatar || !isURL(value)) return;
    let live = true;
    api.checkImage(value).then(
      (r) => {
        if (live) valuePath = r.path;
      },
      () => {},
    );
    return () => {
      live = false;
    };
  });

  $effect(() => {
    if (!open) return;
    const down = (e: PointerEvent) => {
      const t = e.target as Node;
      if (panel?.contains(t) || button?.contains(t)) return;
      open = false;
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        open = false;
        button?.focus();
      }
    };
    document.addEventListener("pointerdown", down, true);
    document.addEventListener("keydown", key, true);
    // Follow the button: a scroll, a phone keyboard resizing the window.
    window.addEventListener("resize", place);
    document.addEventListener("scroll", place, true);
    return () => {
      document.removeEventListener("pointerdown", down, true);
      document.removeEventListener("keydown", key, true);
      window.removeEventListener("resize", place);
      document.removeEventListener("scroll", place, true);
    };
  });
</script>

<button
  bind:this={button}
  type="button"
  class="pick"
  class:compact
  aria-haspopup="dialog"
  aria-expanded={open}
  aria-label={compact ? t("iconPicker.current", { label, value: value || t("iconPicker.none.lower") }) : undefined}
  title={compact ? value || t("iconPicker.noIcon") : undefined}
  onclick={toggle}
>
  <span class="current">
    {#if !isURL(value)}<IconGlyph icon={value} {fallback} />{:else if valuePath}<img src={valuePath} alt="" />{/if}
  </span>
  {#if !compact}<span class="name">{value || t("channelForm.category.none")}</span>{/if}
  <span class="chevron" aria-hidden="true"><Icon name="chevron" size={14} /></span>
</button>

{#if open}
  <Portal>
  <div
    bind:this={panel}
    class="icon-panel"
    role="dialog"
    aria-label={t("iconPicker.choose")}
    style:top="{pos.top}px"
    style:left="{pos.left}px"
  >
    <div class="grid">
      {#each ICON_GRID as [name, d] (name)}
        <button type="button" class:on={value === name} title={name} aria-label={name} onclick={() => choose(name)}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path {d} /></svg>
        </button>
      {/each}
    </div>
    <p class="hint">
      {#if avatar}
        {t("iconPicker.type.avatar")}
      {:else}
        {t("iconPicker.type")}
      {/if}
    </p>
    <!-- Not a form: the picker sits inside the channel's form. -->
    <div class="free">
      <input
        bind:value={text}
        onkeydown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            submitTyped();
          }
        }}
        maxlength={avatar ? 2048 : 64}
        placeholder={avatar ? "mdi-server, 🩺, GS, https://…" : "mdi-server, sh-sonarr, 🔥, AB…"}
        aria-label={avatar ? t("iconPicker.input.avatar") : t("iconPicker.input")}
        autocomplete="off"
        spellcheck="false"
      />
      <span class="preview" aria-hidden="true">
        <!-- Only once checked: each name typed on the way would be asked to the server. -->
        {#if status === "ok" || status === "text"}<IconGlyph icon={typed} />{/if}
        {#if status === "url" && urlPath}<img src={urlPath} alt="" />{/if}
      </span>
      <button
        class="btn small"
        type="button"
        disabled={blocked}
        onclick={submitTyped}>{t("iconPicker.pick")}</button
      >
    </div>
    <p class="status" class:err={status === "unknown" || status === "invalid"} aria-live="polite">
      {#if status === "checking"}
        {isURL(typed) ? t("iconPicker.downloading") : t("iconPicker.searching")}
      {:else if status === "unknown"}
        {t("iconPicker.unknown")}
      {:else if status === "ok" && typedRef}
        {iconKey(typedRef)}
      {:else if status === "text"}
        {t("iconPicker.asIs")}
      {:else if status === "url"}
        {t("iconPicker.urlOk")}
      {:else if status === "invalid" && urlError}
        {urlError}
      {:else if status === "invalid"}
        {avatar ? t("iconPicker.invalid.avatar") : t("iconPicker.invalid")}
      {/if}
    </p>
    <div class="links">
      <span>{t("iconPicker.names")}</span>
      {#each ICON_SETS as s (s.label)}
        <a href={s.url} target="_blank" rel="noopener noreferrer">{s.label}</a>
      {/each}
      <button type="button" class="btn small ghost none" onclick={() => choose("")}>{t("channelForm.category.none")}</button>
    </div>
  </div>
  </Portal>
{/if}

<style>
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 11rem;
    padding: 0.45rem 0.6rem;
    border-radius: 4px;
    background: var(--bg-deep);
    color: var(--text);
    font: inherit;
    font-weight: 400;
    text-align: left;
  }
  .pick.compact {
    min-width: 0;
    padding: 0.45rem 0.5rem;
  }
  .pick:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -1px;
  }
  .current {
    display: inline-grid;
    place-items: center;
    width: 1.4rem;
    font-size: 1.1rem;
    font-weight: 700;
    color: var(--text-muted);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: 0.85rem;
    color: var(--text-muted);
  }
  .chevron {
    display: inline-flex;
    margin-left: auto;
    color: var(--text-faint);
  }
  .icon-panel {
    position: fixed;
    z-index: 1000;
    width: min(360px, calc(100vw - 16px));
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    padding: 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-side);
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.3);
    font-size: 0.85rem;
    font-weight: 400;
    color: var(--text);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(34px, 1fr));
    gap: 2px;
    max-height: 180px;
    overflow-y: auto;
  }
  .grid button {
    display: grid;
    place-items: center;
    aspect-ratio: 1;
    border-radius: 4px;
    color: var(--text);
    padding: 0;
  }
  .grid button:hover,
  .grid button:focus-visible {
    background: var(--bg-hover);
    outline: none;
  }
  .grid button.on {
    background: var(--bg-active);
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .grid svg {
    width: 20px;
    height: 20px;
    fill: currentColor;
  }
  .free {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .free input {
    flex: 1;
    min-width: 0;
  }
  .preview {
    display: grid;
    place-items: center;
    flex: none;
    width: 2rem;
    height: 2rem;
    border-radius: 4px;
    background: var(--bg-deep);
    font-size: 1.15rem;
  }
  .hint {
    margin: 0;
    color: var(--text-muted);
  }
  .current img,
  .preview img {
    width: 1.3em;
    height: 1.3em;
    border-radius: 50%;
    object-fit: cover;
  }
  .status {
    margin: 0;
    color: var(--text-muted);
    min-height: 1.2em;
  }
  .status.err {
    color: var(--danger);
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 0.75rem;
  }
  .links a {
    color: var(--text-muted);
  }
  .none {
    margin-left: auto;
  }
</style>
