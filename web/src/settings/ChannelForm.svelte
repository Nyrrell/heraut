<script lang="ts">
  // Create or edit a channel. save() returns an error sentence, or null.
  import IconPicker from "../components/IconPicker.svelte";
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
  } = $props();

  // A copy: the form edits its own values until saved.
  // svelte-ignore state_referenced_locally
  const start = { ...initial };
  let name = $state(start.name);
  let slug = $state(start.slug);
  // svelte-ignore state_referenced_locally
  let slugTouched = $state(!creating);
  let icon = $state(start.icon);
  let hasColor = $state(start.color !== null);
  let color = $state(hexColor(start.color));
  let categoryId = $state(start.category_id === null ? "" : String(start.category_id));
  let mode = $state<Mode>(start.default_mode);
  let days = $state(start.retention_days === null ? "" : String(start.retention_days));
  let count = $state(start.retention_count === null ? "" : String(start.retention_count));
  let error = $state<string | null>(null);
  let busy = $state(false);

  const uid = Math.random().toString(36).slice(2, 8);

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
      color: hasColor ? parseHex(color) : null,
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

<form class="panel channel-form" onsubmit={submit}>
  <div class="grid">
    <label class="field">
      <span>{t("common.name")}</span>
      <input bind:value={name} maxlength="100" required />
    </label>
    <label class="field">
      <span>Slug</span>
      <input class="mono" bind:value={slug} oninput={() => (slugTouched = true)} maxlength="64" required disabled={managed} />
      {#if managed}
        {@const [before, after] = tParts("channelForm.slug.fromFile", "command")}
        <small>{before}<span class="mono">heraut admin apply</span>{after}</small>
      {:else}
        {@const [before, after] = tParts("channelForm.slug.hint", "params")}
        <small>{before}<span class="mono">?channel=</span>, <span class="mono">heraut::channel</span>{after}</small>
      {/if}
    </label>
    <div class="field">
      <span>{t("common.icon")}</span>
      <span><IconPicker bind:value={icon} /></span>
      <small>{t("channelForm.icon.hint")}</small>
    </div>
    <div class="field">
      <span>{t("channelForm.color")}</span>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={hasColor} /> {t("channelForm.color.custom")}</label>
        {#if hasColor}<input type="color" bind:value={color} aria-label={t("channelForm.color")} />{/if}
      </div>
    </div>
    <label class="field">
      <span>{t("channelForm.category")}</span>
      <select bind:value={categoryId}>
        <option value="">{t("channelForm.category.none")}</option>
        {#each categories as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
      </select>
    </label>
    <label class="field">
      <span>{t("channelForm.mode")}</span>
      <select bind:value={mode}>
        {#each MODES as m (m)}<option value={m}>{modeLabel(m)}</option>{/each}
      </select>
      <small>{t("channelForm.mode.hint", { hint: modeHint(mode) })}</small>
    </label>
    <div class="field">
      <span>{t("channelForm.retention")}</span>
      <div class="row">
        <label class="inline" for="days-{uid}">
          <input id="days-{uid}" type="number" min="1" step="1" bind:value={days} placeholder="∞" /> {t("channelForm.retention.days")}
        </label>
        <label class="inline" for="count-{uid}">
          <input id="count-{uid}" type="number" min="1" step="1" bind:value={count} placeholder="∞" /> {t("channelForm.retention.messages")}
        </label>
      </div>
      <small>{t("channelForm.retention.hint")}</small>
    </div>
    {#if rhythmLoaded}
      <div class="field">
        <span>{t("channelForm.quiet")}</span>
        <div class="row">
          <select bind:value={rhythmKind} aria-label={t("channelForm.quiet.label")}>
            <option value="auto">{t("channelForm.quiet.auto")}</option>
            <option value="every">{t("channelForm.quiet.every")}</option>
            <option value="none">{t("channelForm.quiet.none")}</option>
          </select>
          {#if rhythmKind === "every"}
            <input class="mono short" bind:value={every} placeholder="1d" aria-label={t("channelForm.quiet.interval")} />
          {/if}
          {#if rhythmKind !== "none"}
            <label class="inline">{t("channelForm.quiet.grace")} <input class="mono short" bind:value={grace} placeholder="auto" /></label>
          {/if}
        </div>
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
    {/if}
  </div>
  {#if threadRhythms.length > 0}
    <div class="field">
      <span>{t("channelForm.threadRhythms")}</span>
      <ul class="threads">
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
            <button class="btn ghost small" type="button" onclick={() => forgetThread(th)}>{t("channelForm.quiet.auto")}</button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if threadModes.length > 0}
    <div class="field">
      <span>{t("channelForm.threadModes")}</span>
      <ul class="threads">
        {#each threadModes as th (th.key)}
          <li>
            <span class="mono">{th.key}</span>
            <span class="muted">{t("channelForm.threadModes.everywhere", { mode: threadModeInfo(th.mode).label.toLowerCase() })}</span>
            <button class="btn ghost small" type="button" onclick={() => app.setThreadMode(th.cid, th.key, "")}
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

  <div class="actions-row">
    <button class="btn primary" type="submit" disabled={busy}>{creating ? t("channelForm.create") : t("common.save")}</button>
    <button class="btn ghost" type="button" onclick={cancel}>{t("common.cancel")}</button>
  </div>
</form>

<style>
  .channel-form {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 0.75rem 1rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
    min-height: 2rem;
  }
  .inline {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.9rem;
  }
  .inline input,
  .short {
    width: 5.5rem;
  }
  .threads {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .threads li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .threads .btn {
    margin-left: auto;
  }
  .muted {
    color: var(--text-muted);
  }
</style>
