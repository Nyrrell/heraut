<script lang="ts" generics="T extends string">
  // A choice among a few options, side by side, one of them on: radio
  // buttons, so that the arrow keys move between them.
  let {
    options,
    value = $bindable(),
    label,
    labelledby,
    onchange,
  }: {
    // lang: an option in another language than the page (English).
    options: { value: T; label: string; lang?: string }[];
    value: T;
    // The group's name, or the id of what names it.
    label?: string;
    labelledby?: string;
    // Called on a choice, when the value is not bound.
    onchange?: (value: T) => void;
  } = $props();

  const name = "seg-" + Math.random().toString(36).slice(2, 8);
</script>

<div class="segmented" role="radiogroup" aria-label={label} aria-labelledby={labelledby}>
  {#each options as o (o.value)}
    <label class:on={value === o.value} lang={o.lang}>
      <input
        class="sr-only"
        type="radio"
        {name}
        value={o.value}
        checked={value === o.value}
        onchange={() => {
          value = o.value;
          onchange?.(o.value);
        }}
      />{o.label}
    </label>
  {/each}
</div>

<style>
  .segmented {
    display: inline-flex;
    max-width: 100%;
    padding: 3px;
    gap: 2px;
    border: 1px solid var(--field-border);
    border-radius: 8px;
    background: var(--bg);
  }
  label {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 28px;
    padding: 0 12px;
    border-radius: 6px;
    color: var(--text-muted);
    font-size: 0.8125rem;
    font-weight: 550;
    text-align: center;
    cursor: pointer;
    transition:
      background-color var(--dur-fast) ease-out,
      color var(--dur-fast) ease-out;
  }
  label:hover {
    color: var(--text);
  }
  label.on {
    background: var(--bg-over);
    color: var(--text-strong);
    box-shadow: 0 0 0 1px var(--border-over);
  }
  label:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  @media (max-width: 760px) {
    .segmented {
      display: flex;
    }
    label {
      flex: 1;
      min-height: 36px;
      padding: 0 8px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    label {
      transition: none;
    }
  }
</style>
