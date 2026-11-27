<script lang="ts" module>
  // Line icons drawn on a 24×24 grid, in the style of Lucide (ISC).
  const PATHS = {
    // Settings: three sliders.
    settings: "M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1M15 4v4M9 10v4M17 16v4",
    // Log out: door and arrow.
    logout: "M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9",
    // Mark all as read: double check.
    readAll: "M18 6 7 17l-5-5M22 10l-7.5 7.5L13 16",
    trash: "M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v5M14 11v5",
    external: "M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6",
    copy: "M9 9h11v11H9zM15 9V4H4v11h5",
    // Thread: two speech bubbles.
    thread: "M14 9a2 2 0 0 1-2 2H6l-4 4V4a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2zM18 9h2a2 2 0 0 1 2 2v11l-4-4h-6a2 2 0 0 1-2-2v-1",
    // Mark as unread: a speech bubble with a dot.
    unread: "M13 4H5a2 2 0 0 0-2 2v13l4-4h11a2 2 0 0 0 2-2v-3M19 3a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z",
    plus: "M12 5v14M5 12h14",
    // Resolved: a check; reopen: a turning arrow.
    check: "M20 6 9 17l-5-5",
    reopen: "M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5",
    // Edit: a pencil.
    edit: "M17 3a2.8 2.8 0 0 1 4 4L7.5 20.5 2 22l1.5-5.5z",
    // A category: a folder.
    folder: "M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9l-.8-1.2A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2z",
    // Search: magnifying glass.
    search: "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM21 21l-5-5",
  } as const;
  export type IconName = keyof typeof PATHS;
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
