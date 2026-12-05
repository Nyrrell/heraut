import { describe, expect, it } from "vitest";
import { example, FORMATS, highlightJson, reformat, remoteImages } from "./preview";
import { i18n } from "./i18n.svelte";
import type { Message } from "./types";

const base: Message = { id: 0, channel_id: 0, priority: "normal", content_format: "markdown", embeds: [], created_at: 0 } as unknown as Message;

describe("preview", () => {
  it("colours JSON, even unfinished", () => {
    expect(highlightJson('{"a": "<b>", "n": -1.5e3, "t": true}')).toBe(
      '<span class="punct">{</span><span class="key">"a"</span><span class="punct">:</span> <span class="str">"&lt;b&gt;"</span><span class="punct">,</span> ' +
        '<span class="key">"n"</span><span class="punct">:</span> <span class="num">-1.5e3</span><span class="punct">,</span> ' +
        '<span class="key">"t"</span><span class="punct">:</span> <span class="lit">true</span><span class="punct">}</span>\n',
    );
    expect(highlightJson('{"a": "b\\"c')).toBe('<span class="punct">{</span><span class="key">"a"</span><span class="punct">:</span> <span class="str">"b\\"c</span>\n');
  });
  it("has valid examples", () => {
    for (const lang of ["fr", "en"] as const) {
      i18n.lang = lang;
      for (const f of FORMATS) expect(reformat(example(f))).toBe(example(f));
    }
  });
  it("reformats JSON, refuses the rest", () => {
    expect(reformat('{"a":1}')).toBe('{\n  "a": 1\n}');
    expect(reformat("{")).toBeNull();
  });
  it("counts the remote images it cannot show", () => {
    const o = "https://heraut.example";
    const m = {
      ...base,
      author_icon: "https://cdn.example/a.png",
      embeds: [{ image: { url: "https://cdn.example/i.png" }, thumbnail: { url: o + "/api/v1/blobs/x" } }],
    } as Message;
    expect(remoteImages(m, o)).toBe(2);
    expect(remoteImages(base, o)).toBe(0);
  });
});
