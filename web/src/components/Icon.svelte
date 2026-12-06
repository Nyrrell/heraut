<script lang="ts" module>
  // Line icons drawn on a 24×24 grid, in the style of Lucide (ISC).
  const PATHS = {
    // Settings: three sliders.
    settings: "M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1M15 4v4M9 10v4M17 16v4",
    // Log out: door and arrow.
    logout: "M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9",
    // Mark all as read: double check.
    readAll: "M18 6 7 17l-5-5M22 10l-7.5 7.5L13 16",
    // More actions: three dots.
    more: "M12 11a1 1 0 1 0 0 2 1 1 0 0 0 0-2zM19 11a1 1 0 1 0 0 2 1 1 0 0 0 0-2zM5 11a1 1 0 1 0 0 2 1 1 0 0 0 0-2z",
    // A message's JSON: braces.
    braces: "M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5a2 2 0 0 0 2 2h1M16 21h1a2 2 0 0 0 2-2v-5a2 2 0 0 1 2-2 2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1",
    trash: "M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v5M14 11v5",
    external: "M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6",
    copy: "M9 9h11v11H9zM15 9V4H4v11h5",
    download: "M12 3v12M7 10l5 5 5-5M5 21h14",
    // Thread: two speech bubbles.
    thread: "M14 9a2 2 0 0 1-2 2H6l-4 4V4a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2zM18 9h2a2 2 0 0 1 2 2v11l-4-4h-6a2 2 0 0 1-2-2v-1",
    // Mark as unread: a speech bubble with a dot.
    unread: "M13 4H5a2 2 0 0 0-2 2v13l4-4h11a2 2 0 0 0 2-2v-3M19 3a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z",
    plus: "M12 5v14M5 12h14",
    // A channel's colour: none, or one of its own.
    ban: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM5.6 5.6l12.8 12.8",
    pipette: "m2 22 1-1h3l9-9M3 21v-3l9-9M15 6l3.4-3.4a2.1 2.1 0 1 1 3 3L18 9l.4.4a2.1 2.1 0 1 1-3 3l-3.8-3.8a2.1 2.1 0 1 1 3-3l.4.4",
    // The sections of the settings.
    hash: "M4 9h16M4 15h16M10 3 8 21M16 3l-2 18",
    key: "M7.5 21a5.5 5.5 0 1 0 0-11 5.5 5.5 0 0 0 0 11zM11.4 12.1 21 2.5M15.5 8.5l3 3M18 6l2.5 2.5",
    monitor: "M3 4h18v12H3zM8 20h8M12 16v4",
    contrast: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 3v18",
    phone: "M7 2h10a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 18h2",
    bookmarkOff: "m2 2 20 20M5 5v16l7-4 7 4v-2M9 3h8a2 2 0 0 1 2 2v9",
    clock: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2",
    // The tones, on the rail of a channel.
    toneError: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM15 9l-6 6M9 9l6 6",
    toneWarning: "M10.3 3.9 2 18a2 2 0 0 0 1.7 3h16.6a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0zM12 9v4M12 17h.01",
    toneSuccess: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zm-4 9 3 3 5-6",
    toneInfo: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 16v-5M12 8h.01",
    home: "M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z",
    // A thread's notifications: default, silent (a bell with a minus),
    // muted (a struck bell).
    bell: "M10.3 21a2 2 0 0 0 3.4 0M3.3 15.3A1 1 0 0 0 4 17h16a1 1 0 0 0 .7-1.7C19.4 14 18 12.5 18 8A6 6 0 0 0 6 8c0 4.5-1.4 6-2.7 7.3",
    bellMinus:
      "M10.3 21a2 2 0 0 0 3.4 0M15 8h6M16.2 3.8A6 6 0 0 0 6 8c0 4.5-1.4 6-2.7 7.3A1 1 0 0 0 4 17h16a1 1 0 0 0 .7-1.7 9.4 9.4 0 0 1-2-3.3",
    bellOff:
      "M10.3 21a2 2 0 0 0 3.4 0M17 17H4a1 1 0 0 1-.7-1.7C4.6 14 6 12.5 6 8a6 6 0 0 1 .3-1.7M2 2l20 20M8.7 3A6 6 0 0 1 18 8c0 2.7.8 4.7 1.7 6",
    // Resolved: a check; reopen: a turning arrow.
    check: "M20 6 9 17l-5-5",
    reopen: "M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5",
    // Put aside to deal with later ("À traiter"): a bookmark.
    bookmark: "m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z",
    // Edit: a pencil.
    edit: "M17 3a2.8 2.8 0 0 1 4 4L7.5 20.5 2 22l1.5-5.5z",
    // A category: a folder.
    folder: "M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2z",
    // Back (phones): a chevron pointing left; forward (opens something):
    // pointing right.
    back: "m15 18-6-6 6-6",
    forward: "m9 18 6-6-6-6",
    // Fold / unfold: a chevron pointing down (turned when folded).
    chevron: "m6 9 6 6 6-6",
    // Close: a cross.
    close: "M18 6 6 18M6 6l12 12",
    // A handle dragged up and down (date rail): two chevrons.
    upDown: "m7 15 5 5 5-5M7 9l5-5 5 5",
    // Show / hide a password: an eye, struck when hidden text would show.
    eye: "M2.06 12.35a1 1 0 0 1 0-.7 10.75 10.75 0 0 1 19.88 0 1 1 0 0 1 0 .7 10.75 10.75 0 0 1-19.88 0M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z",
    eyeOff:
      "M10.73 5.08a10.74 10.74 0 0 1 11.2 6.57 1 1 0 0 1 0 .7 10.75 10.75 0 0 1-1.44 2.49M14.08 14.16a3 3 0 0 1-4.24-4.24M17.48 17.5a10.75 10.75 0 0 1-15.42-5.15 1 1 0 0 1 0-.7 10.75 10.75 0 0 1 4.45-5.14M2 2l20 20",
    // Search: magnifying glass.
    search: "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM21 21l-5-5",
    // Héraut's pages: the documentation (a book), release notes (a page
    // of text), the code (brackets), a newer release (an arrow up).
    book: "M4 19.5V5a2 2 0 0 1 2-2h14v18H6.5a2.5 2.5 0 0 1 0-5H20",
    notes: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M16 13H8M16 17H8M10 9H8",
    code: "m16 18 6-6-6-6M8 6l-6 6 6 6",
    upgrade: "M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zM16 12l-4-4-4 4M12 16V8",
  } as const;
  export type IconName = keyof typeof PATHS;

  // The same icon as markup, for DOM built outside Svelte (rendered
  // Markdown).
  export function iconSvg(name: IconName, size = 18): string {
    return `<svg class="icon" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${PATHS[name]}"/></svg>`;
  }
</script>

<script lang="ts">
  let { name, size = 18 }: { name: IconName; size?: number } = $props();
</script>

<svg
  class="icon"
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  <path d={PATHS[name]} />
</svg>

<style>
  .icon {
    display: block;
    flex: none;
  }
</style>
