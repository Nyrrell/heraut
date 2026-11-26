// Horizontal swipes on a phone: the pane follows the finger, the one
// beneath shows through, and letting go far or fast enough goes there.

export const PHONE = "(max-width: 760px)";

// Below this distance (px), a gesture is not yet a swipe nor a scroll.
const SLOP = 10;

// direction tells what a gesture that moved dx, dy is, once it moved
// enough: a swipe in the wanted direction (dir 1: to the right, -1: to the
// left), or something else (a scroll, the other way). null: too early.
export function direction(
  dx: number,
  dy: number,
  dir: 1 | -1,
): "swipe" | "other" | null {
  if (Math.abs(dx) < SLOP && Math.abs(dy) < SLOP) return null;
  return dx * dir > 0 && Math.abs(dx) > Math.abs(dy) * 1.5 ? "swipe" : "other";
}

// commits tells whether letting go goes on: past a third of the width, or
// a quick flick (px/ms) of some length.
export function commits(
  distance: number,
  width: number,
  velocity: number,
): boolean {
  return distance > width / 3 || (velocity > 0.5 && distance > 40);
}

export interface SwipeOptions {
  dir: 1 | -1;
  // Checked when a touch starts and when it turns into a swipe: whether
  // this pane can be swiped now.
  enabled: () => boolean;
  // The swipe started: show the pane beneath.
  onStart: () => void;
  // Let go far enough: go there (the pane is out of view).
  onCommit: () => void;
  // The swipe ended, either way: hide the pane beneath again.
  onEnd: () => void;
  // Instead of this pane going away, the one returned comes over it, from
  // the side the finger moves away from (shown by onStart).
  reveal?: () => HTMLElement | null | undefined;
}

const ANIMATION = 180; // ms

// swipe is a Svelte action: the node follows a horizontal swipe.
export function swipe(node: HTMLElement, options: SwipeOptions) {
  let opts = options;
  let start: { x: number; y: number; t: number } | null = null;
  let state: "idle" | "deciding" | "swiping" = "idle";
  let last = { dx: 0, t: 0, v: 0 };
  let width = 0;

  // The pane that moves: this one, or the one that comes over it.
  const moving = (): HTMLElement => opts.reveal?.() ?? node;

  // set moves the pane by dx (the finger's way); a revealed pane starts
  // a full width away, on the other side.
  function set(dx: number, animate: boolean): void {
    const el = moving();
    const x = opts.reveal ? dx - opts.dir * width : dx;
    el.style.transition = animate
      ? `transform ${ANIMATION}ms ease-out`
      : "none";
    el.style.transform = x ? `translateX(${x}px)` : "";
  }
  function reset(): void {
    const el = moving();
    el.style.transition = "";
    el.style.transform = "";
    el.style.willChange = "";
  }

  function onStart(e: TouchEvent): void {
    if (
      state === "swiping" ||
      e.touches.length !== 1 ||
      !matchMedia(PHONE).matches ||
      !opts.enabled()
    )
      return;
    if (scrollsSideways(e.target as Element | null, node, opts.dir)) return;
    const t = e.touches[0];
    start = { x: t.clientX, y: t.clientY, t: e.timeStamp };
    last = { dx: 0, t: e.timeStamp, v: 0 };
    state = "deciding";
  }

  function onMove(e: TouchEvent): void {
    if (!start || state === "idle") return;
    const t = e.touches[0];
    const dx = t.clientX - start.x;
    const dy = t.clientY - start.y;
    if (state === "deciding") {
      const d = direction(dx, dy, opts.dir);
      if (d === null) return;
      // Checked again: something else may have taken the gesture since
      // (a channel picked up by a long press).
      if (d === "other" || !opts.enabled()) {
        state = "idle";
        return;
      }
      state = "swiping";
      width = node.offsetWidth; // the revealed pane is not shown yet
      moving().style.willChange = "transform";
      opts.onStart();
    }
    e.preventDefault(); // no vertical scroll while swiping
    const moved = Math.max(0, dx * opts.dir) * opts.dir;
    const dt = e.timeStamp - last.t;
    if (dt > 0) last = { dx: moved, t: e.timeStamp, v: (moved - last.dx) / dt };
    set(moved, false);
  }

  function onEnd(): void {
    if (state !== "swiping") {
      state = "idle";
      return;
    }
    const distance = Math.abs(last.dx);
    if (commits(distance, width, last.v * opts.dir)) {
      set(width * opts.dir, true);
      setTimeout(() => {
        opts.onCommit();
        reset();
        opts.onEnd();
        state = "idle";
      }, ANIMATION);
    } else {
      set(0, true);
      setTimeout(() => {
        reset();
        opts.onEnd();
        state = "idle";
      }, ANIMATION);
    }
    start = null;
  }

  node.addEventListener("touchstart", onStart, { passive: true });
  node.addEventListener("touchmove", onMove, { passive: false });
  node.addEventListener("touchend", onEnd);
  node.addEventListener("touchcancel", onEnd);
  return {
    update(o: SwipeOptions) {
      opts = o;
    },
    destroy() {
      node.removeEventListener("touchstart", onStart);
      node.removeEventListener("touchmove", onMove);
      node.removeEventListener("touchend", onEnd);
      node.removeEventListener("touchcancel", onEnd);
    },
  };
}

// scrollsSideways tells whether the touch is on something that scrolls
// sideways in that direction (wide code, a table), or a field: the gesture
// is theirs.
function scrollsSideways(
  el: Element | null,
  root: HTMLElement,
  dir: 1 | -1,
): boolean {
  for (let e = el; e && e !== root; e = e.parentElement) {
    if (e instanceof HTMLInputElement || e instanceof HTMLTextAreaElement)
      return true;
    if (e.scrollWidth > e.clientWidth + 1) {
      const o = getComputedStyle(e).overflowX;
      // A swipe to the right scrolls back towards the start.
      if (
        (o === "auto" || o === "scroll") &&
        (dir > 0
          ? e.scrollLeft > 0
          : e.scrollLeft + e.clientWidth < e.scrollWidth - 1)
      )
        return true;
    }
  }
  return false;
}
