<script lang="ts">
  // Discord embed layout: color bar, author, title, description,
  // fields (inline ones share a row), thumbnail on the right, image,
  // footer and timestamp.
  import { embedTimestamp, fieldRows, localImage, safeUrl } from "../lib/embed";
  import { cssColor, fullDate, shortDate } from "../lib/format";
  import type { Embed } from "../lib/types";
  import { t } from "../lib/i18n.svelte";
  import Content from "./Content.svelte";

  let { embed: e }: { embed: Embed } = $props();

  const url = $derived(safeUrl(e.url));
  const authorUrl = $derived(safeUrl(e.author?.url));
  // Images: heraut's own copies only (see localImage).
  const authorIcon = $derived(localImage(e.author?.icon_url));
  const footerIcon = $derived(localImage(e.footer?.icon_url));
  const thumbnail = $derived(localImage(e.thumbnail?.url));
  const image = $derived(localImage(e.image?.url));
  // An image was sent but cannot be shown.
  const imageMissing = $derived(!!e.image && (e.image.unavailable || !image));
  const rows = $derived(fieldRows(e.fields ?? [], !!thumbnail));
  const ts = $derived(embedTimestamp(e.timestamp));

  // A broken image is hidden rather than shown as a broken icon.
  function hideOnError(node: HTMLImageElement) {
    const hide = () => node.classList.add("broken");
    node.addEventListener("error", hide);
    return () => node.removeEventListener("error", hide);
  }
</script>

<div class="embed" style:border-left-color={cssColor(e.color, "var(--border)")}>
  <div class="grid" class:has-thumb={!!thumbnail}>
    <div class="body">
      {#if e.author}
        <div class="author">
          {#if authorIcon}
            <img src={authorIcon} alt="" referrerpolicy="no-referrer" loading="lazy" {@attach hideOnError} />
          {/if}
          {#if authorUrl}
            <a href={authorUrl} target="_blank" rel="noopener noreferrer nofollow">{e.author.name}</a>
          {:else}
            <span>{e.author.name}</span>
          {/if}
        </div>
      {/if}
      {#if e.title}
        <div class="title">
          {#if url}
            <a href={url} target="_blank" rel="noopener noreferrer nofollow"><Content text={e.title} inline /></a>
          {:else}
            <Content text={e.title} inline />
          {/if}
        </div>
      {/if}
      {#if e.description}
        <div class="description"><Content text={e.description} /></div>
      {/if}
      {#if rows.length}
        <div class="fields">
          {#each rows as row, r (r)}
            <div class="row cols-{row.length}">
              {#each row as f, i (i)}
                <div class="field">
                  <div class="name"><Content text={f.name} inline /></div>
                  <div class="value"><Content text={f.value} /></div>
                </div>
              {/each}
            </div>
          {/each}
        </div>
      {/if}
    </div>
    {#if thumbnail}
      <a class="thumbnail" href={thumbnail} target="_blank" rel="noopener noreferrer nofollow">
        <img src={thumbnail} alt="" referrerpolicy="no-referrer" loading="lazy" {@attach hideOnError} />
      </a>
    {/if}
    {#if image}
      <a class="image" href={image} target="_blank" rel="noopener noreferrer nofollow">
        <img src={image} alt="" referrerpolicy="no-referrer" loading="lazy" {@attach hideOnError} />
      </a>
    {:else if imageMissing}
      <div class="image-missing">{t("embed.imageMissing")}</div>
    {/if}
    {#if e.footer || ts !== null}
      <div class="footer">
        {#if footerIcon}
          <img src={footerIcon} alt="" referrerpolicy="no-referrer" loading="lazy" {@attach hideOnError} />
        {/if}
        {#if e.footer}<span>{e.footer.text}</span>{/if}
        {#if e.footer && ts !== null}<span class="sep">•</span>{/if}
        {#if ts !== null}
          <time datetime={new Date(ts).toISOString()} title={fullDate(ts)}>{shortDate(ts)}</time>
        {/if}
      </div>
    {/if}
  </div>
</div>

<style>
  /* A framed block, its colour on the left edge. 560 px, growing with
     the window past 2550 px up to 750 px, as the channel's column
     (ChannelView). */
  .embed {
    max-width: clamp(560px, 22vw, 750px);
    margin-top: 4px;
    border: 1px solid var(--border);
    border-left: 3px solid;
    border-radius: 8px;
    background: var(--bg-embed);
  }
  :global(.card) .embed {
    background: var(--bg);
  }
  .grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px 14px;
    padding: 12px 14px;
  }
  .grid.has-thumb {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .image,
  .footer {
    grid-column: 1 / -1;
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    min-width: 0;
  }
  .author {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 0.75rem;
    line-height: 1rem;
    font-weight: 550;
    color: var(--text-strong);
  }
  .author a {
    color: inherit;
  }
  .author img {
    width: 20px;
    height: 20px;
    border-radius: 5px;
    object-fit: cover;
  }
  .title {
    font-weight: 550;
    color: var(--text-strong);
  }
  .title a {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .fields {
    display: grid;
    gap: 0.5rem;
  }
  .row {
    display: grid;
    gap: 0.5rem;
  }
  .cols-2 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .cols-3 {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .name {
    font-size: 0.75rem;
    line-height: 1rem;
    font-weight: 550;
    color: var(--text-muted);
  }
  .thumbnail {
    margin-top: 0.5rem;
  }
  /* A fixed box: in an auto column, an image without intrinsic size
     (an SVG with only a viewBox) would collapse to 0. */
  .thumbnail img {
    display: block;
    width: 80px;
    height: 80px;
    border-radius: 4px;
    object-fit: contain;
  }
  .image img {
    display: block;
    max-width: 100%;
    max-height: 300px;
    border-radius: 4px;
    object-fit: contain;
  }
  .image-missing {
    padding: 0.75rem;
    border: 1px dashed var(--border);
    border-radius: 4px;
    color: var(--text-muted);
    font-size: 0.8rem;
    text-align: center;
  }
  .footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    font-size: 0.6875rem;
    line-height: 0.875rem;
    color: var(--text-muted);
  }
  .footer img {
    width: 20px;
    height: 20px;
    border-radius: 5px;
    object-fit: cover;
  }
  img:global(.broken) {
    display: none;
  }
  @media (max-width: 480px) {
    .cols-3 {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
