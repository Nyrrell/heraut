<script lang="ts">
  // Create or edit a channel. save() returns an error sentence, or null.
  import IconPicker from "../components/IconPicker.svelte";
  import Icon from "../components/Icon.svelte";
  import Segmented from "../components/Segmented.svelte";
  import ConfirmButton from "../components/ConfirmButton.svelte";
  import ConfirmText from "../components/ConfirmText.svelte";
  import { channelColor, PALETTE } from "../lib/format";
  import { hexColor, modeHint, modeLabel, MODES, optionalInt, parseHex, slugify, SLUG_PATTERN } from "../lib/settings";
  import type { Category, ChannelFields, Expectation, Mode } from "../lib/types";
  import { app } from "../lib/app.svelte";
  import { threadModeInfo } from "../lib/threadmode";
  import { api, errorText } from "../lib/api";
  import { home } from "../lib/home.svelte";
  import { declaredLabel, graceLabel } from "../lib/home";
  import { onMount } from "svelte";
  import { t, tParts } from "../lib/i18n.svelte";

  let {
    initial,
    categories,
    creating = false,
    managed = false,
    channelId,
    save,
    cancel,
    remove,
  }: {
    initial: ChannelFields;
    categories: Category[];
    creating?: boolean;
    // Declared in a file: everything can change but the slug.
    managed?: boolean;
    // An existing channel: its rhythm (the home page's quiet channels) is
    // edited here too.
    channelId?: number;
    save: (f: ChannelFields) => Promise<string | null>;
    cancel: () => void;
    // Deleting the channel, from its form in the settings.
    remove?: () => void;
  } = $props();

  // A copy: the form edits its own values until saved.
  // svelte-ignore state_referenced_locally
  const start = { ...initial };
  let name = $state(start.name);
  let slug = $state(start.slug);
  // svelte-ignore state_referenced_locally
  let slugTouched = $state(!creating);
  let icon = $state(start.icon);
  // A colour of the palette (its stored value), none, or one of its own.
  let colorChoice = $state<number | "none" | "custom">(
    start.color === null ? "none" : PALETTE.some((p) => p.dark === start.color) ? start.color : "custom",
  );
  let color = $state(hexColor(start.color));
  let categoryId = $state(start.category_id === null ? "" : String(start.category_id));
  let mode = $state<Mode>(start.default_mode);
  let days = $state(start.retention_days === null ? "" : String(start.retention_days));
  let count = $state(start.retention_count === null ? "" : String(start.retention_count));
  let error = $state<string | null>(null);
  let busy = $state(false);

  const uid = Math.random().toString(36).slice(2, 8);
  let deleting = $state(false);

  // A colour of its own is the same in both themes: say where it reads
  // poorly (under 3:1 against the channel list).
  function luminance(c: number): number {
    const ch = [c >> 16, (c >> 8) & 255, c & 255].map((v) => {
      const x = v / 255;
      return x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2];
  }
  function contrast(a: number, b: number): number {
    const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
    return (x + 0.05) / (y + 0.05);
  }
  const lowContrast = $derived.by(() => {
    const c = parseHex(color);
    if (colorChoice !== "custom" || c === null) return null;
    if (contrast(c, 0xedf1f6) < 3) return t("channelForm.color.lowLight");
    if (contrast(c, 0x0b101b) < 3) return t("channelForm.color.lowDark");
    return null;
  });

  // The rhythm: learned ("auto"), declared, or never watched; and the
  // threads' own (set by "Ignorer" on the home page or by the file).
  let rhythmLoaded = $state(false);
  let rhythmKind = $state<"auto" | "every" | "none">("auto");
  let every = $state("");
  let grace = $state("");
  let rhythmStart = { every: "", grace: "" };
  let threadRhythms = $state<Expectation[]>([]);
  const DURATION = /^\s*[1-9][0-9]{0,4}(m|h|d|w|mo)\s*$/;
  onMount(async () => {
    if (channelId === undefined) return;
    try {
      const list = (await api.expectations()).expectations.filter((e) => e.channel_id === channelId);
      const own = list.find((e) => e.thread_key === "");
      if (own) {
        rhythmKind = own.every === "none" ? "none" : own.every ? "every" : "auto";
        every = own.every === "none" ? "" : own.every;
        grace = own.grace;
        rhythmStart = { every: own.every, grace: own.grace };
      }
      threadRhythms = list.filter((e) => e.thread_key !== "" && (e.every || e.grace));
      rhythmLoaded = true;
    } catch {
      // Without it, the rest of the form still works.
    }
  });
  // The threads quieted for every device (set from the message actions).
  const threadModes = $derived(
    Object.entries(app.state.threadModes)
      .map(([k, mode]) => ({ key: k.slice(k.indexOf(":") + 1), cid: Number(k.slice(0, k.indexOf(":"))), mode }))
      .filter((t) => t.cid === channelId)
      .sort((a, b) => a.key.localeCompare(b.key)),
  );
  function rhythmValue(): { every: string; grace: string } | string {
    if (rhythmKind === "none") return { every: "none", grace: "" };
    if (rhythmKind === "every" && !DURATION.test(every)) return t("channelForm.error.every");
    if (grace.trim() && (!DURATION.test(grace) || grace.trim().endsWith("mo")))
      return t("channelForm.error.grace");
    return { every: rhythmKind === "every" ? every.trim() : "", grace: grace.trim() };
  }
  async function forgetThread(e: Expectation) {
    try {
      await api.setExpectation(e.channel_id, e.thread_key, "", "");
      threadRhythms = threadRhythms.filter((t) => t !== e);
      home.refresh(0);
    } catch (err) {
      error = errorText(err);
    }
  }

  // While creating, the slug follows the name until it is edited.
  $effect(() => {
    if (!slugTouched) slug = slugify(name);
  });

  const slugChanged = $derived(!creating && slug !== start.slug);
  const slugWarning = $derived(tParts("channelForm.slugChanged", "param"));

  function validate(): ChannelFields | string {
    if (!name.trim()) return t("channelForm.error.name");
    if (!SLUG_PATTERN.test(slug)) return t("channelForm.error.slug");
    const d = optionalInt(days);
    const c = optionalInt(count);
    if (d === undefined || c === undefined) return t("channelForm.error.retention");
    if ([...icon].length > 64) return t("channelForm.error.icon");
    return {
      name: name.trim(),
      slug,
      icon: icon.trim(),
      color: colorChoice === "none" ? null : colorChoice === "custom" ? parseHex(color) : colorChoice,
      category_id: categoryId === "" ? null : Number(categoryId),
      default_mode: mode,
      position: start.position, // set by dragging the channel in the sidebar
      retention_days: d,
      retention_count: c,
    };
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    const f = validate();
    if (typeof f === "string") {
      error = f;
      return;
    }
    let rhythm: { every: string; grace: string } | null = null;
    if (rhythmLoaded && channelId !== undefined) {
      const r = rhythmValue();
      if (typeof r === "string") {
        error = r;
        return;
      }
      if (r.every !== rhythmStart.every || r.grace !== rhythmStart.grace) rhythm = r;
    }
    busy = true;
    if (rhythm && channelId !== undefined) {
      try {
        await api.setExpectation(channelId, "", rhythm.every, rhythm.grace);
        rhythmStart = rhythm;
        home.refresh(0);
      } catch (err) {
        error = errorText(err);
        busy = false;
        return;
      }
    }
    error = await save(f);
    busy = false;
  }
</script>

<!-- Labels on the left when there is room, above their field otherwise
     (a phone, the dialog of the sidebar). -->
<form class="channel-form" onsubmit={submit}>
  <div class="frow">
    <label class="flabel" for="name-{uid}">{t("common.name")}</label>
    <div class="fctl">
      <input id="name-{uid}" bind:value={name} maxlength="100" required />
    </div>
  </div>
  <div class="frow">
    <label class="flabel" for="slug-{uid}">Slug</label>
    <div class="fctl">
      <input
        id="slug-{uid}"
        class="mono"
        bind:value={slug}
        oninput={() => (slugTouched = true)}
        maxlength="64"
        required
        disabled={managed}
        aria-describedby="slug-hint-{uid}"
      />
      <small id="slug-hint-{uid}">
        {#if managed}
          {@const [before, after] = tParts("channelForm.slug.fromFile", "command")}
          {before}<span class="mono">heraut admin apply</span>{after}
        {:else}
          {@const [before, after] = tParts("channelForm.slug.hint", "params")}
          {before}<span class="mono">?channel=</span>, <span class="mono">heraut::channel</span>{after}
        {/if}
      </small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="icon-{uid}">{t("common.icon")}</span>
    <div class="fctl">
      <IconPicker bind:value={icon} inline tint={colorChoice === "none" ? undefined : colorChoice === "custom" ? color : channelColor(colorChoice)} />
      <small>{t("channelForm.icon.hint")}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="color-{uid}">{t("channelForm.color")}</span>
    <div class="fctl">
      <div class="swatches" role="radiogroup" aria-labelledby="color-{uid}">
        <label class="swatch none" class:on={colorChoice === "none"} title={t("channelForm.color.none")}>
          <input class="sr-only" type="radio" name="color-{uid}" value="none" bind:group={colorChoice} aria-label={t("channelForm.color.none")} />
          <Icon name="ban" size={16} />
        </label>
        {#each PALETTE as p (p.name)}
          <label class="swatch" class:on={colorChoice === p.dark} title={t(`channelForm.color.${p.name}`)}>
            <input class="sr-only" type="radio" name="color-{uid}" value={p.dark} bind:group={colorChoice} aria-label={t(`channelForm.color.${p.name}`)} />
            <span class="disc" style:background={channelColor(p.dark)}></span>
          </label>
        {/each}
        <label class="swatch custom" class:on={colorChoice === "custom"} title={t("channelForm.color.custom")}>
          <input class="sr-only" type="radio" name="color-{uid}" value="custom" bind:group={colorChoice} aria-label={t("channelForm.color.custom")} />
          {#if colorChoice === "custom"}<span class="disc" style:background={color}></span>{:else}<Icon name="pipette" size={15} />{/if}
        </label>
      </div>
      {#if colorChoice === "custom"}
        <input class="custom-color" type="color" bind:value={color} aria-label={t("channelForm.color.custom")} />
      {/if}
      {#if lowContrast}<small class="warn-text">{lowContrast}</small>{/if}
      <small>{t("channelForm.color.hint")}</small>
    </div>
  </div>
  <div class="frow">
    <label class="flabel" for="cat-{uid}">{t("channelForm.category")}</label>
    <div class="fctl">
      <select id="cat-{uid}" bind:value={categoryId}>
        <option value="">{t("channelForm.category.none")}</option>
        {#each categories as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
      </select>
    </div>
  </div>
  <div class="frow">
    <span class="flabel" id="mode-{uid}">{t("channelForm.mode")}</span>
    <div class="fctl">
      <Segmented bind:value={mode} labelledby="mode-{uid}" options={MODES.map((m) => ({ value: m, label: modeLabel(m) }))} />
      <small>{t("channelForm.mode.hint", { hint: modeHint(mode) })}</small>
    </div>
  </div>
  <div class="frow">
    <span class="flabel">{t("channelForm.retention")}</span>
    <div class="fctl">
      <div class="inputs">
        <label class="inline">
          <input type="number" min="1" step="1" bind:value={days} placeholder="∞" />
          {t("channelForm.retention.days")}
        </label>
        <label class="inline">
          <input type="number" min="1" step="1" bind:value={count} placeholder="∞" />
          {t("channelForm.retention.messages")}
        </label>
      </div>
      <small>{t("channelForm.retention.hint")}</small>
    </div>
  </div>
  {#if rhythmLoaded}
    <div class="frow">
      <span class="flabel" id="quiet-{uid}">{t("channelForm.quiet")}</span>
      <div class="fctl">
        <Segmented
          bind:value={rhythmKind}
          label={t("channelForm.quiet.label")}
          options={[
            { value: "auto", label: t("channelForm.quiet.auto") },
            { value: "every", label: t("channelForm.quiet.every") },
            { value: "none", label: t("channelForm.quiet.none") },
          ]}
        />
        {#if rhythmKind !== "none"}
          <div class="inputs">
            {#if rhythmKind === "every"}
              <label class="inline">
                {t("channelForm.quiet.interval")}
                <input class="mono" bind:value={every} placeholder="1d" />
              </label>
            {/if}
            <label class="inline">{t("channelForm.quiet.grace")} <input class="mono" bind:value={grace} placeholder="auto" /></label>
          </div>
        {/if}
        <small>
          {#if rhythmKind === "none"}
            {t("channelForm.quiet.none.hint")}
          {:else if rhythmKind === "every"}
            {t("channelForm.quiet.every.hint")}
          {:else}
            {t("channelForm.quiet.auto.hint")}
          {/if}
        </small>
      </div>
    </div>
  {/if}
  {#if threadRhythms.length > 0}
    <div class="frow">
      <span class="flabel">{t("channelForm.threadRhythms")}</span>
      <ul class="threads fctl">
        {#each threadRhythms as th (th.thread_key)}
          <li>
            <span class="mono">{th.thread_key}</span>
            <span class="muted"
              >{th.every === "none" ? t("channelForm.quiet.none.short") : th.every ? declaredLabel(th.every) : t("channelForm.quiet.auto.short")}{th.grace
                ? t("channelForm.graceSuffix", { grace: graceLabel(th.grace) })
                : ""}</span
            >
            {#if th.last_at === undefined}<small class="muted">{t("channelForm.noMessage")}</small>{/if}
            {#if th.managed}<small class="muted">({t("channels.fileTag")})</small>{/if}
            <button class="btn small" type="button" onclick={() => forgetThread(th)}>{t("channelForm.quiet.auto")}</button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if threadModes.length > 0}
    <div class="frow">
      <span class="flabel">{t("channelForm.threadModes")}</span>
      <ul class="threads fctl">
        {#each threadModes as th (th.key)}
          <li>
            <span class="mono">{th.key}</span>
            <span class="muted">{t("channelForm.threadModes.everywhere", { mode: threadModeInfo(th.mode).label.toLowerCase() })}</span>
            <button class="btn small" type="button" onclick={() => app.setThreadMode(th.cid, th.key, "")}
              >{t("channelForm.threadModes.reset")}</button
            >
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if slugChanged}
    <p class="form-warn">
      {slugWarning[0]}<span class="mono">?channel={start.slug}</span>{slugWarning[1]}
    </p>
  {/if}
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}

  <div class="frow">
    <span></span>
    <div class="buttons">
      <button class="btn primary" type="submit" disabled={busy}>{creating ? t("channelForm.create") : t("common.save")}</button>
      <button class="btn ghost" type="button" onclick={cancel}>{t("common.cancel")}</button>
      <!-- A channel declared in a file is deleted by removing it from the file. -->
      {#if remove && !managed}
        <span class="end">
          <ConfirmButton
            label={t("common.delete")}
            small={false}
            armed={deleting}
            onarm={() => (deleting = true)}
            ondisarm={() => (deleting = false)}
            onconfirm={remove}
          />
        </span>
      {/if}
    </div>
  </div>
  {#if deleting}
    <ConfirmText><p>{t("channels.deleteConfirm")}</p></ConfirmText>
  {/if}
</form>

<style>
  .channel-form {
    container-type: inline-size;
    display: flex;
    flex-direction: column;
  }
  .frow {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
    padding: 14px 0;
  }
  .frow + .frow {
    border-top: 1px solid var(--border);
  }
  .channel-form > :global(.form-warn),
  .channel-form > :global(.form-error) {
    margin: 4px 0 10px;
  }
  .flabel {
    font-size: 0.8125rem;
    line-height: 1.25rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .fctl {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
    min-width: 0;
  }
  .fctl > input,
  .fctl > select {
    width: 100%;
    max-width: 420px;
  }
  .fctl small {
    font-size: 0.75rem;
    line-height: 1rem;
    color: var(--text-muted);
  }
  .fctl small.warn-text {
    color: var(--warn-strong);
  }
  /* Room enough: the labels in a column on the left, level with the
     fields' text. */
  @container (min-width: 560px) {
    .frow {
      grid-template-columns: 180px minmax(0, 1fr);
      gap: 16px;
    }
    .flabel {
      padding-top: 8px;
    }
  }
  /* Two rows of eight: none, the fourteen colours, one's own. */
  .swatches {
    display: grid;
    grid-template-columns: repeat(8, 28px);
    gap: 8px;
  }
  .swatch {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 7px;
    color: var(--text-muted);
    cursor: pointer;
    overflow: hidden;
  }
  .swatch.on {
    box-shadow:
      0 0 0 2px var(--bg-raised),
      0 0 0 4px var(--text-strong);
  }
  .swatch:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .swatch.none,
  .swatch.custom {
    border: 1px dashed var(--field-border);
  }
  .disc {
    width: 100%;
    height: 100%;
  }
  .swatch.custom .disc {
    border-radius: 6px;
  }
  .custom-color {
    grid-column: 1 / -1;
  }
  .inputs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
  }
  .inline {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--text-muted);
  }
  .inline input {
    width: 6rem;
  }
  .threads {
    list-style: none;
    margin: 0;
    padding: 0;
    align-items: stretch;
  }
  .threads li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    min-height: 36px;
  }
  .threads .btn {
    margin-left: auto;
  }
  .muted {
    color: var(--text-muted);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .end {
    margin-left: auto;
  }
  @media (max-width: 760px) {
    .inline input {
      width: 5rem;
    }
  }
</style>
