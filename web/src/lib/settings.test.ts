import { describe, expect, it } from "vitest";
import { hexColor, optionalInt, parseHex, retentionLabel, slugify, SLUG_PATTERN, sortByPosition, tokenUsage } from "./settings";

describe("settings helpers", () => {
  it.each([
    ["Sauvegardes NAS", "sauvegardes-nas"],
    ["  Élévation -- Été !", "elevation-ete"],
    ["Ça marche_bien", "ca-marche-bien"],
    ["🔥🔥", ""],
    ["x".repeat(70), "x".repeat(64)],
  ])("slugify(%j)", (name, want) => {
    const s = slugify(name);
    expect(s).toBe(want);
    if (s) expect(SLUG_PATTERN.test(s)).toBe(true);
  });

  it("does not end a cut slug with a dash", () => {
    expect(slugify("a".repeat(63) + " b")).toBe("a".repeat(63));
  });

  it("converts colors", () => {
    expect(hexColor(0x2ecc71)).toBe("#2ecc71");
    expect(hexColor(0x0000ff)).toBe("#0000ff");
    expect(parseHex("#2ECC71")).toBe(0x2ecc71);
    expect(parseHex("2ecc71")).toBe(0x2ecc71);
    expect(parseHex("vert")).toBeNull();
  });

  it("reads optional retention values", () => {
    expect(optionalInt("")).toBeNull();
    expect(optionalInt(null)).toBeNull();
    expect(optionalInt("30")).toBe(30);
    expect(optionalInt(7)).toBe(7);
    expect(optionalInt("0")).toBeUndefined();
    expect(optionalInt("-3")).toBeUndefined();
    expect(optionalInt("1.5")).toBeUndefined();
    expect(optionalInt("abc")).toBeUndefined();
  });

  it("labels retention", () => {
    expect(retentionLabel(null, null)).toBe("illimitée");
    expect(retentionLabel(1, null)).toBe("1 jour");
    expect(retentionLabel(30, 500)).toBe("30 jours ou 500 messages");
  });

  it("gives usage examples per kind", () => {
    const o = "https://heraut.example.org";
    expect(tokenUsage("native", o, "nt_x")[1].text).toContain(`Bearer nt_x`);
    expect(tokenUsage("gotify", o, "gt_x")[1].text).toContain(`${o}/message?token=gt_x`);
    expect(tokenUsage("discord", o, "sec", "123")).toEqual([{ label: "URL du webhook", text: `${o}/api/webhooks/123/sec` }]);
  });

  it("sorts by position then id", () => {
    const l = [{ id: 3, position: 1 }, { id: 1, position: 2 }, { id: 2, position: 1 }];
    expect(sortByPosition(l).map((x) => x.id)).toEqual([2, 3, 1]);
  });
});
