<script lang="ts">
  // Its content at the end of <body> (lib/portal.ts): a fixed overlay
  // opened inside a dialog, which a transform would otherwise move.
  import type { Snippet } from "svelte";
  import { portal } from "../lib/portal";

  let { children }: { children: Snippet } = $props();
</script>

<div use:portal>{@render children()}</div>
