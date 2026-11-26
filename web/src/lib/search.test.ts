import { describe, expect, it } from "vitest";
import { emptyForm, filterCount, snippetParts, stripMarkdown, toParams } from "./search";

describe("search", () => {
  it("builds the parameters", () => {
    expect(toParams(emptyForm())).toBeNull();
    expect(toParams({ ...emptyForm(), text: "  " })).toBeNull();
    const now = Date.UTC(2026, 10, 26, 12);
    expect(toParams({ ...emptyForm(), text: " disque ", channel: 3, tones: ["error"], period: "week" }, now)).toEqual({
      q: "disque",
      channel: 3,
      tone: ["error"],
      since: now - 7 * 24 * 3600 * 1000,
    });
    const custom = toParams({ ...emptyForm(), period: "custom", from: "2026-11-01", to: "2026-11-02" })!;
    expect(custom.until! - custom.since!).toBe(2 * 24 * 3600 * 1000);
    expect(toParams({ ...emptyForm(), period: "custom", from: "nope" })).toBeNull();
  });

  it("counts the filters", () => {
    expect(filterCount({ ...emptyForm(), tones: ["error", "warning"], sender: "x", period: "day" })).toBe(4);
  });

  it("splits a snippet into plain and matched parts", () => {
    expect(snippetParts("Le \x02NAS\x03 ne \x02répond\x03 pas")).toEqual([
      { text: "Le ", hit: false },
      { text: "NAS", hit: true },
      { text: " ne ", hit: false },
      { text: "répond", hit: true },
      { text: " pas", hit: false },
    ]);
    expect(snippetParts("")).toEqual([]);
  });

  it("strips Markdown from excerpts", () => {
    expect(stripMarkdown("Le NAS ne répond pas sur **/srv/backup**")).toBe("Le NAS ne répond pas sur /srv/backup");
    expect(stripMarkdown("> cité, `code`, *penché* et ~~barré~~")).toBe("cité, code, penché et barré");
    expect(stripMarkdown("Le \x02NAS\x03 est _ok_")).toBe("Le \x02NAS\x03 est ok");
  });
});
