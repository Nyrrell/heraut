// Discord-flavored Markdown (docs/03): **bold**, *italic*, __underline__,
// ~~strike~~, ||spoiler||, `code`, ```blocks```, > and >>> quotes,
// # ## ### headings, -# subtext, lists, [masked](links), bare links and
// <t:unix:style> timestamps. Raw HTML is off, the output goes through
// DOMPurify with an allow-list, and links are http(s) only.

import MarkdownIt, { type StateBlock, type StateInline, type Token } from "markdown-it";
import DOMPurify from "dompurify";
import { discordTime, type TimeStyle } from "./format";

const md = new MarkdownIt("default", { html: false, breaks: true, linkify: true });

// Discord has no tables, images, rules, setext headings, indented code or
// link references. Headings are replaced by the rule below (3 levels).
md.disable(["table", "image", "hr", "lheading", "heading", "code", "reference", "html_block", "html_inline"]);

// Only http(s) and mailto links are kept; the rest stays plain text.
const SAFE_LINK = /^(https?:|mailto:)/i;
md.validateLink = (url) => SAFE_LINK.test(url.trim());

// # / ## / ### headings and -# subtext, as Discord: a space is required,
// and they only start a line.
function headingRule(state: StateBlock, startLine: number, _end: number, silent: boolean): boolean {
  if (state.sCount[startLine] - state.blkIndent >= 4) return false;
  const start = state.bMarks[startLine] + state.tShift[startLine];
  const max = state.eMarks[startLine];
  const m = /^(#{1,3}|-#) +(?=\S)/.exec(state.src.slice(start, max));
  if (!m) return false;
  if (silent) return true;
  const subtext = m[1] === "-#";
  const tag = subtext ? "small" : "h" + m[1].length;
  state.line = startLine + 1;
  const open = state.push(subtext ? "subtext_open" : "heading_open", tag, 1);
  open.markup = m[1];
  open.map = [startLine, state.line];
  const inline = state.push("inline", "", 0);
  inline.content = state.src.slice(start + m[0].length, max).trim();
  inline.map = [startLine, state.line];
  inline.children = [];
  const close = state.push(subtext ? "subtext_close" : "heading_close", tag, -1);
  close.markup = m[1];
  return true;
}
md.block.ruler.before("paragraph", "discord_heading", headingRule, {
  alt: ["paragraph", "reference", "blockquote", "list"],
});
md.renderer.rules.subtext_open = () => '<p class="subtext"><small>';
md.renderer.rules.subtext_close = () => "</small></p>\n";

// __text__ is underline in Discord, not bold.
md.renderer.rules.strong_open = (tokens, i) => (tokens[i].markup === "__" ? "<u>" : "<strong>");
md.renderer.rules.strong_close = (tokens, i) => (tokens[i].markup === "__" ? "</u>" : "</strong>");

// ||spoiler||: the content is parsed as inline Markdown.
function spoilerRule(state: StateInline, silent: boolean): boolean {
  const src = state.src;
  const start = state.pos;
  if (src.charCodeAt(start) !== 0x7c || src.charCodeAt(start + 1) !== 0x7c) return false;
  const end = src.indexOf("||", start + 2);
  if (end < 0 || end > state.posMax || end === start + 2) return false;
  if (!silent) {
    const oldMax = state.posMax;
    state.push("spoiler_open", "span", 1).markup = "||";
    state.pos = start + 2;
    state.posMax = end;
    state.md.inline.tokenize(state);
    state.posMax = oldMax;
    state.push("spoiler_close", "span", -1).markup = "||";
  }
  state.pos = end + 2;
  return true;
}
md.inline.ruler.before("emphasis", "spoiler", spoilerRule);

// The built-in text rule only stops on CommonMark markers; this one also
// stops on "|" so that spoilers can start inside a word run.
const TERMINATORS = new Set("\n!#$%&*+-:<=>@[\\]^_`{}~|".split("").map((c) => c.charCodeAt(0)));
md.inline.ruler.at("text", (state, silent) => {
  let pos = state.pos;
  while (pos < state.posMax && !TERMINATORS.has(state.src.charCodeAt(pos))) pos++;
  if (pos === state.pos) return false;
  if (!silent) state.pending += state.src.slice(state.pos, pos);
  state.pos = pos;
  return true;
});
md.renderer.rules.spoiler_open = () =>
  '<span class="spoiler" role="button" tabindex="0" aria-label="Spoiler" aria-expanded="false">';
md.renderer.rules.spoiler_close = () => "</span>";

// <t:1700000000> and <t:1700000000:R>.
const TIME = /^<t:(-?\d{1,13})(?::([tTdDfFR]))?>/;
function timeRule(state: StateInline, silent: boolean): boolean {
  if (state.src.charCodeAt(state.pos) !== 0x3c) return false;
  const m = TIME.exec(state.src.slice(state.pos, state.posMax));
  if (!m) return false;
  const ms = Number(m[1]) * 1000;
  if (Number.isNaN(new Date(ms).getTime())) return false;
  if (!silent) {
    const t = state.push("discord_time", "time", 0);
    t.meta = { ms, style: (m[2] ?? "f") as TimeStyle };
  }
  state.pos += m[0].length;
  return true;
}
md.inline.ruler.before("autolink", "discord_time", timeRule);
md.renderer.rules.discord_time = (tokens, i) => {
  const { ms, style } = tokens[i].meta as { ms: number; style: TimeStyle };
  const t = discordTime(ms, style);
  const esc = md.utils.escapeHtml;
  return `<time class="mention" datetime="${esc(new Date(ms).toISOString())}" title="${esc(t.title)}">${esc(t.text)}</time>`;
};

// Fenced code: no syntax highlighting, the language is dropped.
md.renderer.rules.fence = (tokens, i) => {
  const t: Token = tokens[i];
  return `<pre><code>${md.utils.escapeHtml(t.content)}</code></pre>\n`;
};

// >>> quotes the rest of the message (outside code fences).
export function expandBlockQuotes(src: string): string {
  const lines = src.split("\n");
  let fence = false;
  for (let i = 0; i < lines.length; i++) {
    if (/^\s*(```|~~~)/.test(lines[i])) fence = !fence;
    if (!fence && /^>>> ?/.test(lines[i])) {
      const rest = [lines[i].replace(/^>>> ?/, ""), ...lines.slice(i + 1)];
      return [...lines.slice(0, i), ...rest.map((l) => "> " + l)].join("\n");
    }
  }
  return src;
}

// --- Sanitizing ---

const ALLOWED_TAGS = [
  "p", "br", "strong", "em", "u", "s", "del", "code", "pre", "blockquote",
  "h1", "h2", "h3", "small", "ul", "ol", "li", "a", "span", "time",
];
const ALLOWED_ATTR = ["href", "class", "role", "tabindex", "aria-label", "aria-expanded", "datetime", "title", "start"];

let hooked = false;
function purify(html: string): string {
  if (!hooked) {
    // Every link opens elsewhere and leaks nothing; others lose href.
    DOMPurify.addHook("afterSanitizeAttributes", (node) => {
      if (node.tagName !== "A") return;
      const href = node.getAttribute("href") ?? "";
      if (!SAFE_LINK.test(href)) node.removeAttribute("href");
      node.setAttribute("target", "_blank");
      node.setAttribute("rel", "noopener noreferrer nofollow");
    });
    hooked = true;
  }
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOW_DATA_ATTR: false,
  });
}

// renderMarkdown renders a message body or an embed description.
export function renderMarkdown(src: string): string {
  return purify(md.render(expandBlockQuotes(src)));
}

// renderInline renders one line without blocks (embed titles, field names).
export function renderInline(src: string): string {
  return purify(md.renderInline(src));
}
