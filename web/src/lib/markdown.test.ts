// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { expandBlockQuotes, renderInline, renderMarkdown } from "./markdown";

const strip = (html: string) => html.replace(/\n/g, "");

describe("Discord Markdown", () => {
  it.each([
    ["**gras**", "<p><strong>gras</strong></p>"],
    ["*italique* _aussi_", "<p><em>italique</em> <em>aussi</em></p>"],
    ["__souligné__", "<p><u>souligné</u></p>"],
    ["___les deux___", "<p><em><u>les deux</u></em></p>"],
    ["~~barré~~", "<p><s>barré</s></p>"],
    ["`code`", "<p><code>code</code></p>"],
    ["\\*pas en gras\\*", "<p>*pas en gras*</p>"],
    ["ligne 1\nligne 2", "<p>ligne 1<br>ligne 2</p>"],
    ["# Titre", "<h1>Titre</h1>"],
    ["### Petit", "<h3>Petit</h3>"],
    ["#### Trop", "<p>#### Trop</p>"],
    ["#collé", "<p>#collé</p>"],
    ["-# discret", '<p class="subtext"><small>discret</small></p>'],
    ["> cité\nsuite", "<blockquote><p>cité<br>suite</p></blockquote>"],
    ["- a\n- b", "<ul><li>a</li><li>b</li></ul>"],
    ["1. a\n2. b", "<ol><li>a</li><li>b</li></ol>"],
    ["---", "<p>---</p>"],
    ["    indenté", "<p>indenté</p>"],
    ["| a | b |\n|---|---|\n| 1 | 2 |", "<p>| a | b |<br>|---|---|<br>| 1 | 2 |</p>"],
  ])("%j", (src, want) => {
    expect(strip(renderMarkdown(src))).toBe(want);
  });

  it("renders fenced code without interpreting it", () => {
    expect(strip(renderMarkdown("```sh\n**x** <b>y</b>\n```"))).toBe(
      "<pre><code>**x** &lt;b&gt;y&lt;/b&gt;</code></pre>",
    );
  });

  it("renders masked and bare links, opened elsewhere", () => {
    const a = '<a href="https://example.org" target="_blank" rel="noopener noreferrer nofollow">';
    expect(strip(renderMarkdown("[site](https://example.org)"))).toBe(`<p>${a}site</a></p>`);
    expect(strip(renderMarkdown("voir https://example.org"))).toBe(`<p>voir ${a}https://example.org</a></p>`);
    expect(strip(renderMarkdown("<https://example.org>"))).toBe(`<p>${a}https://example.org</a></p>`);
  });

  it("renders spoilers with Markdown inside", () => {
    expect(renderInline("||**secret**||")).toBe(
      '<span class="spoiler" role="button" tabindex="0" aria-label="Spoiler" aria-expanded="false"><strong>secret</strong></span>',
    );
    expect(renderInline("a || b")).toBe("a || b");
    expect(renderInline("||||")).toBe("||||");
  });

  it("renders Discord timestamps", () => {
    const out = renderInline("<t:1763694120:D>");
    expect(out).toMatch(/^<time class="mention" datetime="2025-11-21T03:02:00.000Z" title="[^"]+">21 novembre 2025<\/time>$/);
    expect(renderInline("<t:1763694120>")).toContain(">21 novembre 2025 à");
    expect(renderInline("<t:abc:R>")).toBe("&lt;t:abc:R&gt;");
    expect(renderInline("<t:1:X>")).toBe("&lt;t:1:X&gt;");
  });

  it("does not parse blocks inline", () => {
    expect(renderInline("# pas un titre")).toBe("# pas un titre");
  });

  it("expands >>> quotes outside code fences", () => {
    expect(expandBlockQuotes("avant\n>>> a\nb")).toBe("avant\n> a\n> b");
    expect(expandBlockQuotes("```\n>>> a\n```")).toBe("```\n>>> a\n```");
    expect(strip(renderMarkdown(">>> a\n\nb"))).toBe("<blockquote><p>a</p><p>b</p></blockquote>");
  });
});

// Every rendering must only hold allowed tags, no event handler, no style,
// and http(s)/mailto links.
const ALLOWED = new Set(["P", "BR", "STRONG", "EM", "U", "S", "DEL", "CODE", "PRE", "BLOCKQUOTE", "H1", "H2", "H3", "SMALL", "UL", "OL", "LI", "A", "SPAN", "TIME"]);

function assertSafe(html: string) {
  const root = document.createElement("div");
  root.innerHTML = html;
  for (const el of root.querySelectorAll("*")) {
    expect(ALLOWED.has(el.tagName), `tag ${el.tagName} in ${html}`).toBe(true);
    for (const attr of el.attributes) {
      expect(attr.name.startsWith("on"), `${attr.name} in ${html}`).toBe(false);
      expect(attr.name).not.toBe("style");
      expect(attr.name).not.toBe("src");
    }
    const href = el.getAttribute("href");
    if (href !== null) expect(href, html).toMatch(/^(https?:|mailto:)/i);
  }
}

describe("XSS", () => {
  const payloads = [
    "<script>alert(1)</script>",
    "<img src=x onerror=alert(1)>",
    '<a href="javascript:alert(1)">x</a>',
    "<svg onload=alert(1)>",
    "<iframe src=https://evil.example></iframe>",
    '<div style="background:url(javascript:alert(1))">x</div>',
    "[x](javascript:alert(1))",
    "[x](JaVaScRiPt:alert(1))",
    "[x](  javascript:alert(1))",
    "[x](java&#x09;script:alert(1))",
    "[x](&#106;avascript:alert(1))",
    "[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)",
    "[x](vbscript:msgbox(1))",
    "[x](file:///etc/passwd)",
    '[x](https://ok.example" onmouseover="alert(1))',
    "[x](https://ok.example 'title\" onmouseover=\"alert(1)')",
    "<javascript:alert(1)>",
    "javascript:alert(1)",
    "![img](https://evil.example/x.png)",
    "![x](javascript:alert(1))",
    "||<img src=x onerror=alert(1)>||",
    "||[x](javascript:alert(1))||",
    '<t:1"onmouseover="alert(1):R>',
    "<t:99999999999999:R>",
    "```\n</code></pre><script>alert(1)</script>\n```",
    "`<script>alert(1)</script>`",
    "# <img src=x onerror=alert(1)>",
    "-# <script>alert(1)</script>",
    ">>> <script>alert(1)</script>",
    "[x][ref]\n\n[ref]: javascript:alert(1)",
    "<a href='https://ok.example'>lien brut</a>",
    "&lt;script&gt;alert(1)&lt;/script&gt;",
  ];

  it.each(payloads)("%j", (src) => {
    const block = renderMarkdown(src);
    const inline = renderInline(src);
    assertSafe(block);
    assertSafe(inline);
    for (const out of [block, inline]) {
      expect(out).not.toMatch(/<(script|img|iframe|svg|div)\b/i);
      expect(out).not.toMatch(/<a [^>]*href="\s*(javascript|vbscript|data|file):/i);
    }
  });

  it("keeps the text of raw HTML visible", () => {
    expect(strip(renderMarkdown("<b>x</b>"))).toBe("<p>&lt;b&gt;x&lt;/b&gt;</p>");
  });
});
