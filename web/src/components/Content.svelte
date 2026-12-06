<script lang="ts">
  // Message text. "markdown" goes through lib/markdown (sanitized HTML),
  // "text" (messages imported from Gotify, before v0.6.0) is shown as is,
  // escaped.
  import { tick } from "svelte";
  import { renderInline, renderMarkdown } from "../lib/markdown";
  import { t } from "../lib/i18n.svelte";
  import { iconSvg } from "./Icon.svelte";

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

  // Code blocks get a copy button in their corner (shown on hover where
  // there is one); it turns to a check for a moment once copied.
  function codeCopy(node: HTMLElement) {
    void html;
    void tick().then(() => {
      for (const pre of node.querySelectorAll<HTMLPreElement>("pre")) {
        if (pre.parentElement?.classList.contains("code-block")) continue;
        const wrap = document.createElement("div");
        wrap.className = "code-block";
        pre.replaceWith(wrap);
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "code-copy";
        btn.title = t("common.copy");
        btn.setAttribute("aria-label", t("common.copy"));
        btn.innerHTML = iconSvg("copy", 15);
        wrap.append(pre, btn);
      }
    });
    const timers = new Set<ReturnType<typeof setTimeout>>();
    const onClick = async (ev: MouseEvent) => {
      const btn = (ev.target as Element).closest?.(".code-copy");
      if (!(btn instanceof HTMLButtonElement)) return;
      ev.preventDefault();
      ev.stopPropagation();
      const code = (btn.parentElement?.querySelector("pre")?.textContent ?? "").replace(/\n$/, "");
      try {
        await navigator.clipboard.writeText(code);
      } catch {
        return;
      }
      btn.innerHTML = iconSvg("check", 15);
      btn.classList.add("copied");
      btn.title = t("common.copied");
      btn.setAttribute("aria-label", t("common.copied"));
      const timer = setTimeout(() => {
        timers.delete(timer);
        btn.innerHTML = iconSvg("copy", 15);
        btn.classList.remove("copied");
        btn.title = t("common.copy");
        btn.setAttribute("aria-label", t("common.copy"));
      }, 1500);
      timers.add(timer);
    };
    node.addEventListener("click", onClick);
    return () => {
      node.removeEventListener("click", onClick);
      for (const timer of timers) clearTimeout(timer);
    };
  }
</script>

{#if format === "text"}
  <div class="content plain">{text}</div>
{:else if inline}
  <span class="content md" {@attach spoilers}>{@html html}</span>
{:else}
  <div class="content md" {@attach spoilers} {@attach codeCopy}>{@html html}</div>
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
    .code-block {
      position: relative;
      margin: 0.25rem 0;
    }
    .code-block pre {
      margin: 0;
      padding-right: 44px;
    }
    .code-copy {
      position: absolute;
      top: 6px;
      right: 6px;
      display: grid;
      place-items: center;
      width: 28px;
      height: 28px;
      padding: 0;
      border: 1px solid var(--code-border);
      border-radius: 6px;
      background: var(--bg-code);
      color: var(--text-muted);
      cursor: pointer;
      opacity: 0;
      transition: opacity 0.12s;
    }
    .code-block:hover .code-copy,
    .code-copy:focus-visible,
    .code-copy.copied {
      opacity: 1;
    }
    .code-copy:hover {
      color: var(--text-strong);
      background: var(--bg-hover);
    }
    .code-copy.copied {
      color: var(--ok);
    }
    @media (hover: none) {
      .code-copy {
        opacity: 0.8;
      }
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
