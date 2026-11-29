<script lang="ts">
  // The icon of a channel, a category or an avatar: an emoji (text), or an
  // icon name served by heraut (lib/icons.ts). A monochrome icon takes the
  // current colour (a mask); a logo keeps its own. An unknown name shows
  // the fallback.
  import { iconURL, isMono, parseIcon, probeIcon } from "../lib/icons";

  let { icon, fallback = "" }: { icon: string | undefined | null; fallback?: string } = $props();

  const ref = $derived(parseIcon(icon));
  const url = $derived(ref ? iconURL(ref) : "");
  let failed = $state(false);

  $effect(() => {
    failed = false;
    if (!url) return;
    let live = true;
    probeIcon(url).then((ok) => {
      if (live) failed = !ok;
    });
    return () => {
      live = false;
    };
  });
</script>

{#if ref && !failed}
  {#if isMono(ref)}
    <span class="glyph mono" style:mask-image={`url("${url}")`} style:-webkit-mask-image={`url("${url}")`}></span>
  {:else}
    <img class="glyph" src={url} alt="" />
  {/if}
{:else if ref}
  {fallback}
{:else}
  {icon || fallback}
{/if}

<style>
  .glyph {
    display: inline-block;
    width: 1.1em;
    height: 1.1em;
    vertical-align: -0.15em;
  }
  .mono {
    background: currentColor;
    mask-size: contain;
    mask-repeat: no-repeat;
    mask-position: center;
    -webkit-mask-size: contain;
    -webkit-mask-repeat: no-repeat;
    -webkit-mask-position: center;
  }
  img.glyph {
    object-fit: contain;
  }
</style>
