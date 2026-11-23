import { describe, expect, it } from "vitest";
import { embedTimestamp, fieldRows, localImage, safeUrl } from "./embed";
import type { EmbedField } from "./types";

describe("safeUrl", () => {
  it.each([
    ["https://example.org/a?b=1", "https://example.org/a?b=1"],
    ["http://example.org", "http://example.org/"],
    ["javascript:alert(1)", undefined],
    [" JavaScript:alert(1)", undefined],
    ["data:image/png;base64,AAAA", undefined],
    ["/relative", undefined],
    ["", undefined],
    [undefined, undefined],
  ])("%j", (u, want) => {
    expect(safeUrl(u)).toBe(want);
  });
});

describe("fieldRows", () => {
  const f = (name: string, inline = true): EmbedField => ({ name, value: "v", inline });
  const names = (rows: EmbedField[][]) => rows.map((r) => r.map((x) => x.name).join(""));

  it("puts up to 3 inline fields on a row", () => {
    expect(names(fieldRows([f("a"), f("b"), f("c"), f("d")], false))).toEqual(["abc", "d"]);
  });
  it("puts up to 2 next to a thumbnail", () => {
    expect(names(fieldRows([f("a"), f("b"), f("c")], true))).toEqual(["ab", "c"]);
  });
  it("gives a non-inline field its own row", () => {
    expect(names(fieldRows([f("a"), f("b", false), f("c"), f("d")], false))).toEqual(["a", "b", "cd"]);
    expect(names(fieldRows([f("a", false), f("b", false)], false))).toEqual(["a", "b"]);
  });
  it("handles no fields", () => {
    expect(fieldRows([], false)).toEqual([]);
  });
});

describe("embedTimestamp", () => {
  it("parses ISO dates", () => {
    expect(embedTimestamp("2026-11-21T03:02:00Z")).toBe(Date.UTC(2026, 10, 21, 3, 2));
    expect(embedTimestamp("pas une date")).toBeNull();
    expect(embedTimestamp(undefined)).toBeNull();
  });
});

describe("localImage", () => {
  const o = "https://heraut.example.org";
  it.each([
    ["/api/v1/blobs/" + "a".repeat(64), o + "/api/v1/blobs/" + "a".repeat(64)],
    [o + "/favicon.svg", o + "/favicon.svg"],
    ["https://cdn.example.com/x.png", undefined],
    ["//cdn.example.com/x.png", undefined],
    ["javascript:alert(1)", undefined],
    ["", undefined],
    [undefined, undefined],
  ])("%j", (u, want) => {
    expect(localImage(u, o)).toBe(want);
  });
});
