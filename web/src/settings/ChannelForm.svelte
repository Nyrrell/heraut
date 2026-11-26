<script lang="ts">
  // Create or edit a channel. save() returns an error sentence, or null.
  import { hexColor, MODE_HINTS, MODE_LABELS, optionalInt, parseHex, slugify, SLUG_PATTERN } from "../lib/settings";
  import type { Category, ChannelFields, Mode } from "../lib/types";

  let {
    initial,
    categories,
    creating = false,
    managed = false,
    save,
    cancel,
  }: {
    initial: ChannelFields;
    categories: Category[];
    creating?: boolean;
    // Declared in a file: everything can change but the slug.
    managed?: boolean;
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
  let position = $state(String(start.position));
  let days = $state(start.retention_days === null ? "" : String(start.retention_days));
  let count = $state(start.retention_count === null ? "" : String(start.retention_count));
  let error = $state<string | null>(null);
  let busy = $state(false);

  const uid = Math.random().toString(36).slice(2, 8);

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
    const p = Number(position);
    if (!Number.isInteger(p)) return "La position doit être un entier.";
    if ([...icon].length > 32) return "L'icône est trop longue (32 caractères au plus).";
    return {
      name: name.trim(),
      slug,
      icon: icon.trim(),
      color: hasColor ? parseHex(color) : null,
      category_id: categoryId === "" ? null : Number(categoryId),
      default_mode: mode,
      position: p,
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
    busy = true;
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
      <span>Position</span>
      <input type="number" step="1" bind:value={position} />
      <small>Ordre dans la barre latérale (croissant).</small>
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
  </div>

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
  .inline input {
    width: 5.5rem;
  }
</style>
