import { describe, expect, it } from "vitest";
import { cssColor, dayLabel, shortDate } from "./format";
import { channelPath, parseRoute } from "./router";

describe("format", () => {
  const now = new Date(2026, 10, 22, 18, 30);
  it("formats dates relative to today", () => {
    expect(shortDate(new Date(2026, 10, 22, 9, 5).getTime(), now)).toBe("09:05");
    expect(shortDate(new Date(2026, 10, 21, 23, 59).getTime(), now)).toBe("hier à 23:59");
    expect(shortDate(new Date(2026, 2, 3, 14, 0).getTime(), now)).toBe("3 mars à 14:00");
    expect(shortDate(new Date(2025, 2, 3, 14, 0).getTime(), now)).toBe("3 mars 2025 à 14:00");
    expect(dayLabel(new Date(2026, 10, 22, 0, 1).getTime(), now)).toBe("Aujourd'hui");
    expect(dayLabel(new Date(2026, 10, 21).getTime(), now)).toBe("Hier");
  });
  it("formats colors", () => {
    expect(cssColor(0xe67e22)).toBe("#e67e22");
    expect(cssColor(0x0000ff)).toBe("#0000ff");
    expect(cssColor(null, "x")).toBe("x");
    expect(cssColor(0x1000000, "x")).toBe("x");
  });
});

describe("router", () => {
  it("parses channel routes", () => {
    expect(parseRoute("/")).toEqual({ channel: null });
    expect(parseRoute("/c/backups")).toEqual({ channel: "backups" });
    expect(parseRoute("/c/Bad_Slug")).toEqual({ channel: null });
    expect(channelPath("infra")).toBe("/c/infra");
    expect(channelPath(null)).toBe("/");
  });
});
