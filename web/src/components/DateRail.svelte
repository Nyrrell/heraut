<script lang="ts">
  // The date scroller of a channel, à la Immich: its whole history along a
  // rail (each day as tall as its share of the messages), with the months
  // or days. Pointing shows a date; a click goes to that day, and while
  // the button (or the handle) is held the channel follows, like a
  // scrollbar.
  // On a computer it stays beside the messages. On touch, a handle shows
  // while the channel scrolls; dragging it shows the dates.
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import Icon from "./Icon.svelte";
  import { dayAt, layout, localDate, pointAt, yAt } from "../lib/timeline";
  import type { TimelineDay } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import { dateFormat } from "../lib/format";

  let {
    channelId,
    version,
    scroller,
    atBottom,
    jump,
  }: {
    channelId: number;
    // Changes when the channel's messages change (refetch, debounced).
    version: string;
    scroller: HTMLElement | undefined;
    atBottom: boolean;
    // To the first message from an id on, or to the latest ones (null).
    jump: (id: number | null) => Promise<void>;
  } = $props();

  let days = $state<TimelineDay[]>([]);
  let rail: HTMLDivElement | undefined = $state();
  let height = $state(0);
  const touch = matchMedia("(hover: none)").matches;

  // --- data ---
  let timer: ReturnType<typeof setTimeout> | undefined;
  let loaded = false;
  async function load() {
    try {
      days = (await api.timeline(channelId)).days;
    } catch {
      // Kept as it was: the rail is a convenience.
    }
  }
  $effect(() => {
    void version;
    clearTimeout(timer);
    timer = setTimeout(load, loaded ? 1500 : 0);
    loaded = true;
    return () => clearTimeout(timer);
  });

  const shown = $derived(days.length >= 2);
  const lay = $derived(layout(days, height));

  onMount(() => {
    const ro = new ResizeObserver(() => (height = rail?.clientHeight ?? 0));
    if (rail) ro.observe(rail);
    return () => ro.disconnect();
  });

  // --- where the channel is: the first message at the top of the view ---
  let current = $state<number | null>(null);
  let frame = 0;
  function locate() {
    frame = 0;
    if (!scroller || !shown) return;
    if (atBottom) {
      current = height - 10;
      return;
    }
    const top = scroller.getBoundingClientRect().top + 8;
    const el = [...scroller.querySelectorAll<HTMLElement>("article.message")].find(
      (e) => e.getBoundingClientRect().bottom > top,
    );
    const at = el?.querySelector("time")?.getAttribute("datetime");
    if (!el || !at) return;
    const t = new Date(at);
    const key = `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, "0")}-${String(t.getDate()).padStart(2, "0")}`;
    const i = days.findIndex((d) => d.date === key);
    if (i < 0) return;
    // Within the day: by the message ids, between this day's first and the next's.
    const id = Number(el.id.slice(1));
    const next = days[i + 1]?.first_id ?? id + 1;
    current = yAt(lay, height, i, (id - days[i].first_id) / Math.max(1, next - days[i].first_id));
  }

  // On touch, the handle shows while the channel scrolls.
  let active = $state(false);
  let hideTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const el = scroller;
    if (!el) return;
    // Not for the placement of the channel as it opens.
    const opened = Date.now();
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(locate);
      if (touch && Date.now() - opened > 1000) {
        active = true;
        clearTimeout(hideTimer);
        hideTimer = setTimeout(() => (active = dragging), 1500);
      }
    };
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => el.removeEventListener("scroll", onScroll);
  });
  $effect(() => {
    void lay;
    void atBottom;
    if (!frame) frame = requestAnimationFrame(locate);
  });

  // --- pointing and dragging ---
  let pointer = $state<number | null>(null);
  let dragging = $state(false);
  const hovered = $derived(pointer === null ? null : dayAt(lay, height, pointer));

  function yOf(e: PointerEvent): number {
    const r = rail!.getBoundingClientRect();
    return Math.max(0, Math.min(r.height, e.clientY - r.top));
  }
  // The message at y: within a day, by its share of the day's ids.
  function target(y: number): number | null | undefined {
    if (y >= height - END) return null; // the very end: the latest messages
    const { day, fraction } = pointAt(lay, height, y);
    const d = days[day];
    if (!d) return undefined;
    const next = days[day + 1]?.first_id;
    return next === undefined ? d.first_id : d.first_id + Math.floor(fraction * (next - d.first_id));
  }

  // Following the pointer: one jump at a time, then to where it is by then.
  let busy = false;
  let wanted: number | null | undefined;
  let done: number | null | undefined;
  async function follow(id: number | null | undefined) {
    if (id === undefined) return;
    wanted = id;
    if (busy) return;
    busy = true;
    try {
      while (wanted !== done) {
        const t = wanted;
        await jump(t ?? null);
        done = t;
      }
    } finally {
      busy = false;
    }
  }

  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    dragging = true;
    done = undefined;
    pointer = yOf(e);
    void follow(target(pointer));
  }
  function move(e: PointerEvent) {
    if (touch && !dragging) return;
    pointer = yOf(e);
    if (dragging) void follow(target(pointer));
  }
  function up(e: PointerEvent) {
    if (!dragging) return;
    dragging = false;
    const y = yOf(e);
    if (touch) {
      pointer = null;
      clearTimeout(hideTimer);
      hideTimer = setTimeout(() => (active = false), 1500);
    }
    void follow(target(y));
  }
  function leave() {
    if (!dragging) pointer = null;
  }

  const END = 8; // px at the bottom of the rail that mean "the latest"
  const bubble = $derived.by(() => {
    if (pointer !== null && pointer >= height - END) return t("channel.latest");
    if (hovered === null || !days[hovered]) return "";
    const d = days[hovered];
    const date = dateFormat({ weekday: "short", day: "numeric", month: "long", year: "numeric" }).format(localDate(d.date));
    return `${date} · ${t("home.unread.messages", { count: d.count })}`;
  });
  // The handle (touch): under the finger while dragging, else where the channel is.
  const handleY = $derived(dragging && pointer !== null ? pointer : (current ?? 0));
</script>

<div
  class="rail"
  class:touch
  class:shown
  class:active={active || dragging}
  class:dragging
  bind:this={rail}
  onpointermove={move}
  onpointerleave={leave}
  onpointerdown={touch ? undefined : down}
  onpointerup={up}
  onpointercancel={up}
  role="slider"
  tabindex="-1"
  aria-label={t("rail.label")}
  aria-valuemin={0}
  aria-valuemax={Math.max(0, days.length - 1)}
  aria-valuenow={hovered ?? 0}
  aria-valuetext={bubble || undefined}
>
  {#if shown}
    <div class="marks" aria-hidden="true">
      {#each lay.labels as l (l.y)}
        <span class="label" style:top="{l.y}px">{l.text}</span>
      {/each}
      {#each lay.dots as d (d.y)}
        <span class="dot" style:top="{d.y}px" style:width="{d.r * 2}px" style:height="{d.r * 2}px"></span>
      {/each}
      {#if current !== null && !touch}
        <span class="current" style:transform="translateY({current}px) translateY(-50%)"></span>
      {/if}
    </div>
    {#if pointer !== null}
      <span class="hover-line" style:top="{pointer}px" aria-hidden="true"></span>
      <span class="bubble" style:top="{pointer}px">{bubble}</span>
    {/if}
    {#if touch}
      <button
        class="handle"
        style:top="{handleY}px"
        aria-label={t("rail.handle")}
        onpointerdown={down}
      >
        <Icon name="upDown" size={17} />
      </button>
    {/if}
  {/if}
</div>

<style>
  /* On a computer: a column beside the messages (which hide their own
     scrollbar), its labels on the right. */
  .rail {
    position: relative;
    flex: none;
    width: 0;
    user-select: none;
    touch-action: none;
  }
  /* A thin line on the right edge, the months beside it. */
  .rail.shown:not(.touch) {
    width: 58px;
    cursor: grab;
  }
  .rail.shown:not(.touch)::after {
    content: "";
    position: absolute;
    top: 0;
    bottom: 0;
    right: 10px;
    width: 1px;
    background: var(--border);
    pointer-events: none;
  }
  /* The days and the thumb over the line, not crossed by it. */
  .marks {
    position: absolute;
    inset: 0;
    z-index: 1;
  }
  .label {
    position: absolute;
    right: 22px;
    transform: translateY(-50%);
    font-size: 0.6875rem;
    line-height: 0.875rem;
    color: var(--text-muted);
    white-space: nowrap;
  }
  /* Centred on the line (1 px wide, 10 px from the edge). */
  .dot {
    position: absolute;
    right: 10.5px;
    transform: translate(50%, -50%);
    border-radius: 50%;
    background: var(--text-muted);
    opacity: 0.6;
  }
  .rail.dragging:not(.touch) {
    cursor: grabbing;
  }
  /* Where the channel is: a thumb, as on a scrollbar. */
  .current {
    position: absolute;
    z-index: 2;
    top: 0;
    right: 4px;
    width: 13px;
    height: 3px;
    border-radius: 2px;
    background: var(--accent);
    transition: transform var(--dur-mid) ease-out;
  }
  .rail.dragging .current {
    transition: none;
  }
  .hover-line {
    position: absolute;
    left: 0;
    right: 0;
    height: 1px;
    background: var(--text-muted);
    pointer-events: none;
  }
  .bubble {
    position: absolute;
    right: calc(100% + 8px);
    transform: translateY(-50%);
    z-index: 3;
    padding: 2px 8px;
    border-radius: 6px;
    background: var(--bg-over);
    border: 1px solid var(--border-over);
    box-shadow: var(--shadow-over);
    color: var(--text-strong);
    font-size: 0.75rem;
    line-height: 1rem;
    white-space: nowrap;
    pointer-events: none;
  }

  /* Touch: over the right edge, hidden until the channel scrolls; only the
     handle catches the finger, and the dates show while it is dragged. */
  .rail.touch {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
    width: 76px;
    pointer-events: none;
    opacity: 0;
    transition: opacity 200ms ease-out;
  }
  .rail.touch.shown.active {
    opacity: 1;
  }
  .rail.touch .marks {
    opacity: 0;
    transition: opacity 150ms ease-out;
  }
  .rail.touch.dragging .marks {
    opacity: 1;
    background: linear-gradient(to left, color-mix(in srgb, var(--bg) 92%, transparent), transparent);
  }
  .rail.touch .label {
    right: 46px;
    font-size: 12px;
  }
  .rail.touch .dot {
    right: 52px;
  }
  .rail.touch .bubble {
    right: 52px;
    font-size: 14px;
  }
  .handle {
    position: absolute;
    right: 4px;
    display: grid;
    place-items: center;
    width: 36px;
    height: 44px;
    border-radius: 22px 6px 6px 22px;
    background: var(--bg-active);
    color: var(--text-strong);
    box-shadow: 0 2px 10px rgb(0 0 0 / 0.35);
    transform: translateY(-50%);
    pointer-events: auto;
    touch-action: none;
  }
  .rail.touch:not(.active) .handle {
    pointer-events: none;
  }
  @media (prefers-reduced-motion: reduce) {
    .current,
    .rail.touch,
    .rail.touch .marks {
      transition: none;
    }
  }
</style>
