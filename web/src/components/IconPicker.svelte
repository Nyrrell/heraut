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
    inline = false,
    tint,
  }: {
    value: string;
    // What the sidebar shows without an icon.
    fallback?: string;
    // Only the icon in the button (a row of the settings).
    compact?: boolean;
    label?: string;
    // The avatar of messages: no free text, but 1-2 letters or an image URL.
    avatar?: boolean;
    // Opens in the page, under its row, rather than floating (the
    // channel's form): the icon, its name and "Choisir une icône".
    inline?: boolean;
    // The colour of the current icon (the channel's).
    tint?: string;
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
  // What is typed also narrows the grid to the names that contain it.
  const shown = $derived(typed ? ICON_GRID.filter(([n]) => n.includes(typed.toLowerCase())) : ICON_GRID);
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
    if (!inline) place();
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

  // In the page: Escape folds it.
  $effect(() => {
    if (!open || !inline || !panel) return;
    const el = panel;
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.stopPropagation();
      open = false;
      button?.focus();
    };
    el.addEventListener("keydown", key);
    return () => el.removeEventListener("keydown", key);
  });

  $effect(() => {
    if (!open || inline) return;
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

{#snippet body()}
  <!-- Not a form: the picker sits inside the channel's form. -->
  <div class="search">
    <span class="search-icon" aria-hidden="true"><Icon name="search" size={16} /></span>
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
    <button class="btn small" type="button" disabled={blocked} onclick={submitTyped}>{t("iconPicker.pick")}</button>
  </div>
  {#if shown.length}
    <div class="grid">
      {#each shown as [name, d] (name)}
        <button type="button" class:on={value === name} title={name} aria-label={name} onclick={() => choose(name)}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path {d} /></svg>
        </button>
      {/each}
    </div>
  {/if}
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
    {:else}
      {avatar ? t("iconPicker.type.avatar") : t("iconPicker.type")}
    {/if}
  </p>
  <div class="links">
    <span>{t("iconPicker.names")}</span>
    {#each ICON_SETS as s (s.label)}
      <a href={s.url} target="_blank" rel="noopener noreferrer">{s.label}</a>
    {/each}
    <button type="button" class="btn small none" onclick={() => choose("")}>{t("channelForm.category.none")}</button>
  </div>
{/snippet}

{#if inline}
  <div class="inline-picker">
    <div class="row">
      <span class="current big" style:color={tint}>
        {#if !isURL(value)}<IconGlyph icon={value} {fallback} />{:else if valuePath}<img src={valuePath} alt="" />{/if}
      </span>
      <span class="name">{value || t("iconPicker.noIcon")}</span>
      <button bind:this={button} type="button" class="btn small choose" aria-expanded={open} onclick={toggle}>{t("iconPicker.choose")}</button>
    </div>
    {#if open}
      <div bind:this={panel} class="icon-panel in-page" role="group" aria-label={t("iconPicker.choose")}>
        {@render body()}
      </div>
    {/if}
  </div>
{:else}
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
      <div bind:this={panel} class="icon-panel" role="dialog" aria-label={t("iconPicker.choose")} style:top="{pos.top}px" style:left="{pos.left}px">
        {@render body()}
      </div>
    </Portal>
  {/if}
{/if}

<style>
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 11rem;
    height: 36px;
    padding: 0 10px;
    border: 1px solid var(--field-border);
    border-radius: 8px;
    background: var(--bg);
    color: var(--text);
    font: inherit;
    font-weight: 400;
    text-align: left;
  }
  .pick.compact {
    min-width: 0;
    padding: 0 8px;
  }
  .current {
    display: inline-grid;
    place-items: center;
    width: 1.4rem;
    font-size: 1.1rem;
    font-weight: 700;
    color: var(--text-muted);
  }
  /* The channel's form: its icon in a framed square, in its colour. */
  .current.big {
    flex: none;
    width: 36px;
    height: 36px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .chevron {
    display: inline-flex;
    margin-left: auto;
    color: var(--text-muted);
  }
  .inline-picker {
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: 100%;
    max-width: 480px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .choose {
    flex: none;
  }
  .icon-panel {
    position: fixed;
    z-index: 1000;
    width: min(380px, calc(100vw - 16px));
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px;
    border: 1px solid var(--border-over);
    border-radius: 10px;
    background: var(--bg-over);
    box-shadow: var(--shadow-over);
    font-size: 0.8125rem;
    font-weight: 400;
    color: var(--text);
  }
  .icon-panel.in-page {
    position: static;
    z-index: auto;
    width: auto;
    box-shadow: none;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .search-icon {
    display: inline-flex;
    margin-right: -36px;
    padding-left: 12px;
    position: relative;
    z-index: 1;
    color: var(--text-muted);
    pointer-events: none;
  }
  .search input {
    flex: 1;
    min-width: 0;
    padding-left: 36px;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, 36px);
    gap: 6px;
    max-height: 168px;
    overflow-y: auto;
  }
  .grid button {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
    color: var(--text-muted);
    padding: 0;
  }
  .grid button:hover {
    color: var(--text-strong);
    border-color: var(--border-over);
  }
  .grid button.on {
    border: 2px solid var(--accent);
    color: var(--text-strong);
  }
  .grid svg {
    width: 20px;
    height: 20px;
    fill: currentColor;
  }
  .preview {
    display: grid;
    place-items: center;
    flex: none;
    width: 36px;
    height: 36px;
    border-radius: 8px;
    background: var(--bg);
    font-size: 1.15rem;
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
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
    min-height: 1rem;
  }
  .status.err {
    color: var(--danger);
  }
  .links {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    font-size: 0.75rem;
    color: var(--text-muted);
  }
  .links a {
    color: var(--text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .none {
    margin-left: auto;
  }
</style>
