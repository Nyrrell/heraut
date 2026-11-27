<script lang="ts">
  // Create or edit a channel. save() returns an error sentence, or null.
  import { hexColor, MODE_HINTS, MODE_LABELS, optionalInt, parseHex, slugify, SLUG_PATTERN } from "../lib/settings";
  import type { Category, ChannelFields, Expectation, Mode, ThreadMode } from "../lib/types";
  import { api, errorText } from "../lib/api";
  import { home } from "../lib/home.svelte";
  import { declaredLabel, graceLabel } from "../lib/home";
  import { onMount } from "svelte";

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
  // The threads with a notification mode of their own (set in the thread).
  let threadModes = $state<ThreadMode[]>([]);
  onMount(async () => {
    if (channelId === undefined) return;
    try {
      threadModes = (await api.threadModes()).thread_modes.filter((t) => t.channel_id === channelId);
    } catch {
      // Without it, the rest of the form still works.
    }
  });
  async function resetThreadMode(t: ThreadMode) {
    try {
      await api.setThreadMode(t.channel_id, t.thread_key, "");
      threadModes = threadModes.filter((x) => x !== t);
    } catch (err) {
      error = errorText(err);
    }
  }
  function rhythmValue(): { every: string; grace: string } | string {
    if (rhythmKind === "none") return { every: "none", grace: "" };
    if (rhythmKind === "every" && !DURATION.test(every)) return "Le rythme attendu s'écrit comme 90m, 12h, 1d, 1w ou 1mo.";
    if (grace.trim() && (!DURATION.test(grace) || grace.trim().endsWith("mo")))
      return "La marge s'écrit comme 90m, 12h, 1d ou 1w.";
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

  function validate(): ChannelFields | string {
    if (!name.trim()) return "Le nom est obligatoire.";
    if (!SLUG_PATTERN.test(slug)) return "Le slug ne peut contenir que des minuscules, des chiffres et des tirets (64 au plus), sans tiret au début.";
    const d = optionalInt(days);
    const c = optionalInt(count);
    if (d === undefined || c === undefined) return "Les durées de rétention doivent être des entiers positifs, ou vides pour illimité.";
    if ([...icon].length > 32) return "L'icône est trop longue (32 caractères au plus).";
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
      <span>Nom</span>
      <input bind:value={name} maxlength="100" required />
    </label>
    <label class="field">
      <span>Slug</span>
      <input class="mono" bind:value={slug} oninput={() => (slugTouched = true)} maxlength="64" required disabled={managed} />
      {#if managed}
        <small>Défini par le fichier appliqué avec <span class="mono">heraut admin apply</span>, qui reconnaît le salon par son slug.</small>
      {:else}
        <small>Utilisé par les scripts (<span class="mono">?channel=</span>, <span class="mono">heraut::channel</span>).</small>
      {/if}
    </label>
    <label class="field">
      <span>Icône</span>
      <input bind:value={icon} placeholder="# par défaut, ou un emoji" maxlength="32" />
    </label>
    <div class="field">
      <span>Couleur</span>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={hasColor} /> Personnalisée</label>
        {#if hasColor}<input type="color" bind:value={color} aria-label="Couleur" />{/if}
      </div>
    </div>
    <label class="field">
      <span>Catégorie</span>
      <select bind:value={categoryId}>
        <option value="">Aucune</option>
        {#each categories as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
      </select>
    </label>
    <label class="field">
      <span>Notifications par défaut</span>
      <select bind:value={mode}>
        {#each Object.entries(MODE_LABELS) as [m, label] (m)}<option value={m}>{label}</option>{/each}
      </select>
      <small>{MODE_HINTS[mode]} ; chaque appareil peut le changer.</small>
    </label>
    <div class="field">
      <span>Rétention</span>
      <div class="row">
        <label class="inline" for="days-{uid}">
          <input id="days-{uid}" type="number" min="1" step="1" bind:value={days} placeholder="∞" /> jours
        </label>
        <label class="inline" for="count-{uid}">
          <input id="count-{uid}" type="number" min="1" step="1" bind:value={count} placeholder="∞" /> messages
        </label>
      </div>
      <small>Vide = illimité. Les plus anciens sont supprimés toutes les heures.</small>
    </div>
    {#if rhythmLoaded}
      <div class="field">
        <span>Silence</span>
        <div class="row">
          <select bind:value={rhythmKind} aria-label="Surveillance du silence">
            <option value="auto">Rythme appris</option>
            <option value="every">Attendu tous les…</option>
            <option value="none">Jamais signalé</option>
          </select>
          {#if rhythmKind === "every"}
            <input class="mono short" bind:value={every} placeholder="1d" aria-label="Intervalle attendu" />
          {/if}
          {#if rhythmKind !== "none"}
            <label class="inline">marge <input class="mono short" bind:value={grace} placeholder="auto" /></label>
          {/if}
        </div>
        <small>
          {#if rhythmKind === "none"}
            Ce salon n'apparaît jamais dans les salons silencieux de l'accueil.
          {:else if rhythmKind === "every"}
            90m, 12h, 1d, 1w, 1mo. Signalé à l'accueil après l'intervalle plus la marge (la moitié, un jour au plus).
          {:else}
            D'après l'historique, s'il est régulier. Marge : la moitié de l'intervalle, un jour au plus.
          {/if}
        </small>
      </div>
    {/if}
  </div>
  {#if threadRhythms.length > 0}
    <div class="field">
      <span>Rythme des fils</span>
      <ul class="threads">
        {#each threadRhythms as t (t.thread_key)}
          <li>
            <span class="mono">{t.thread_key}</span>
            <span class="muted">{t.every === "none" ? "jamais signalé" : t.every ? declaredLabel(t.every) : "rythme appris"}{t.grace
                ? `, marge ${graceLabel(t.grace)}`
                : ""}</span>
            {#if t.last_at === undefined}<small class="muted">aucun message</small>{/if}
            {#if t.managed}<small class="muted">(fichier)</small>{/if}
            <button class="btn ghost small" type="button" onclick={() => forgetThread(t)}>Rythme appris</button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if threadModes.length > 0}
    <div class="field">
      <span>Notifications des fils</span>
      <ul class="threads">
        {#each threadModes as t (t.thread_key)}
          <li>
            <span class="mono">{t.thread_key}</span>
            <span class="muted">{MODE_LABELS[t.mode].toLowerCase()}, sur tous les appareils</span>
            <button class="btn ghost small" type="button" onclick={() => resetThreadMode(t)}>Comme le salon</button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if slugChanged}
    <p class="form-warn">
      Changer le slug casse les scripts qui envoient avec <span class="mono">?channel={start.slug}</span>. Les tokens
      dont c'est le salon par défaut continuent de marcher.
    </p>
  {/if}
  {#if error}<p class="form-error" role="alert">{error}</p>{/if}

  <div class="actions-row">
    <button class="btn primary" type="submit" disabled={busy}>{creating ? "Créer le salon" : "Enregistrer"}</button>
    <button class="btn ghost" type="button" onclick={cancel}>Annuler</button>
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
