<script lang="ts">
  // Message text. "markdown" goes through lib/markdown (sanitized HTML),
  // "text" (messages imported from Gotify, before v0.6.0) is shown as is,
  // escaped.
  import { renderInline, renderMarkdown } from "../lib/markdown";

  let {
    text,
    format = "markdown",
    inline = false,
  }: { text: string; format?: "markdown" | "text"; inline?: boolean } = $props();

  const html = $derived(format === "markdown" ? (inline ? renderInline(text) : renderMarkdown(text)) : "");

  // Spoilers are revealed on click or Enter/Space; once shown, a click
  // on a link inside works normally.
  function spoilers(node: HTMLElement) {
    const reveal = (ev: Event) => {
      const s = (ev.target as Element).closest?.(".spoiler:not(.revealed)");
      if (!s) return;
      if (ev instanceof KeyboardEvent && ev.key !== "Enter" && ev.key !== " ") return;
      ev.preventDefault();
      s.classList.add("revealed");
      s.setAttribute("aria-expanded", "true");
      s.removeAttribute("role");
      s.removeAttribute("tabindex");
    };
    node.addEventListener("click", reveal);
    node.addEventListener("keydown", reveal);
    return () => {
      node.removeEventListener("click", reveal);
      node.removeEventListener("keydown", reveal);
    };
  }
</script>

{#if format === "text"}
  <div class="content plain">{text}</div>
{:else if inline}
  <span class="content md" {@attach spoilers}>{@html html}</span>
{:else}
  <div class="content md" {@attach spoilers}>{@html html}</div>
{/if}

<style>
  .content {
    overflow-wrap: anywhere;
  }
  .plain {
    white-space: pre-wrap;
  }
  .md :global {
    p,
    pre,
    blockquote,
    ul,
    ol,
    h1,
    h2,
    h3 {
      margin: 0;
    }
    h1,
    h2,
    h3 {
      margin: 0.5rem 0 0.25rem;
      line-height: 1.25;
      color: var(--text-strong);
    }
    h1 {
      font-size: 1.5rem;
    }
    h2 {
      font-size: 1.25rem;
    }
    h3 {
      font-size: 1rem;
    }
    > :first-child {
      margin-top: 0;
    }
    .subtext {
      font-size: 0.8rem;
      color: var(--text-muted);
    }
    .subtext small {
      font-size: inherit;
    }
    ul,
    ol {
      padding-left: 1.5rem;
    }
    blockquote {
      padding-left: 0.75rem;
      border-left: 4px solid var(--border);
    }
    /* Code: JetBrains Mono 12 px; inline on a framed tint, blocks darker
       than the page, like a console. */
    code {
      font: 0.75rem/1rem var(--font-mono);
      padding: 1px 5px;
      border: 1px solid var(--code-border);
      border-radius: 4px;
      background: var(--bg-code-inline);
    }
    pre {
      margin: 0.25rem 0;
      padding: 10px 12px;
      border: 1px solid var(--code-border);
      border-radius: 8px;
      background: var(--bg-code);
      overflow-x: auto;
      white-space: pre;
    }
    pre code {
      border: 0;
    }
    /* Links in the text: the accent, underlined. */
    a {
      color: var(--accent);
      text-decoration: underline;
      text-underline-offset: 3px;
      text-decoration-thickness: 1px;
    }
    a:hover {
      text-decoration-thickness: 2px;
    }
    pre code {
      padding: 0;
      background: none;
    }
    .mention {
      padding: 0 0.15em;
      border-radius: 3px;
      background: var(--bg-hover);
    }
    .spoiler {
      border-radius: 3px;
      background: var(--bg-deep);
      color: transparent;
      cursor: pointer;
      transition: color 0.1s;
    }
    .spoiler * {
      visibility: hidden;
    }
    .spoiler.revealed {
      background: var(--bg-hover);
      color: inherit;
      cursor: auto;
    }
    .spoiler.revealed * {
      visibility: visible;
    }
  }
</style>
