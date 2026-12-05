import { describe, expect, it } from "vitest";
import { channelColor, cssColor, dayLabel, discordTime, duration, relativeTime, shortDate } from "./format";
import { i18n } from "./i18n.svelte";
import { channelPath, parseRoute, settingsPath, threadPath } from "./router";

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
  it("formats dates in English", () => {
    i18n.lang = "en";
    expect(shortDate(new Date(2026, 10, 21, 23, 59).getTime(), now)).toBe("yesterday at 23:59");
    i18n.clock = "12";
    expect(shortDate(new Date(2026, 10, 21, 23, 59).getTime(), now)).toBe("yesterday at 11:59 PM");
    expect(shortDate(new Date(2026, 2, 3, 14, 0).getTime(), now)).toBe("March 3 at 2:00 PM");
    expect(dayLabel(new Date(2026, 10, 22, 0, 1).getTime(), now)).toBe("Today");
    expect(duration(3 * 86_400_000 + 4 * 3_600_000)).toBe("3 d 4 h");
  });
  it("formats colors", () => {
    expect(cssColor(0xe67e22)).toBe("#e67e22");
    expect(cssColor(0x0000ff)).toBe("#0000ff");
    expect(cssColor(null, "x")).toBe("x");
    expect(cssColor(0x1000000, "x")).toBe("x");
    expect(channelColor(0xff9aa0)).toBe("light-dark(#b42a35, #ff9aa0)");
    expect(channelColor(0x123456)).toBe("#123456");
    expect(channelColor(null)).toBe("var(--text-faint)");
  });
});

describe("router", () => {
  it("parses channel routes", () => {
    const none = { channel: null, message: null, thread: null, settings: null, settingsRoot: false, settingsItem: null, home: false };
    expect(parseRoute("/")).toEqual(none);
    expect(parseRoute("/accueil")).toEqual({ ...none, home: true });
    expect(parseRoute("/c/backups")).toEqual({ ...none, channel: "backups" });
    expect(parseRoute("/c/backups/m/1234")).toEqual({ ...none, channel: "backups", message: 1234 });
    expect(parseRoute("/c/backups/t/1234")).toEqual({ ...none, channel: "backups", thread: 1234 });
    expect(parseRoute("/c/backups/m/0")).toEqual(none);
    expect(parseRoute("/c/backups/m/x")).toEqual(none);
    expect(parseRoute("/c/backups/x/12")).toEqual(none);
    expect(parseRoute("/c/Bad_Slug")).toEqual(none);
    expect(parseRoute("/settings")).toEqual({ ...none, settings: "channels", settingsRoot: true });
    expect(parseRoute("/settings/channels")).toEqual({ ...none, settings: "channels" });
    expect(parseRoute("/settings/channels/backups")).toEqual({ ...none, settings: "channels", settingsItem: "backups" });
    expect(parseRoute("/settings/channels/_new/")).toEqual({ ...none, settings: "channels", settingsItem: "_new" });
    expect(parseRoute("/settings/tokens/12")).toEqual({ ...none, settings: "tokens", settingsItem: "12" });
    expect(parseRoute("/settings/devices/12")).toEqual(none);
    expect(parseRoute("/settings/tokens/")).toEqual({ ...none, settings: "tokens" });
    expect(threadPath("infra", 12)).toBe("/c/infra/t/12");
    expect(parseRoute("/settings/inconnu")).toEqual(none);
    expect(settingsPath("channels")).toBe("/settings/channels");
    expect(settingsPath("devices")).toBe("/settings/devices");
    expect(channelPath("infra")).toBe("/c/infra");
    expect(channelPath(null)).toBe("/");
  });
});

describe("Discord timestamps", () => {
  const now = Date.UTC(2026, 10, 22, 12, 0);
  it("formats relative times", () => {
    expect(relativeTime(now - 3 * 3_600_000, now)).toBe("il y a 3 heures");
    expect(relativeTime(now + 2 * 86_400_000, now)).toBe("après-demain");
    expect(relativeTime(now - 86_400_000, now)).toBe("hier");
    expect(relativeTime(now - 10_000, now)).toBe("il y a 10 secondes");
    expect(relativeTime(now - 400 * 86_400_000, now)).toBe("l’année dernière");
  });
  it("formats each style", () => {
    const ms = new Date(2026, 10, 21, 14, 5, 30).getTime();
    expect(discordTime(ms, "t").text).toBe("14:05");
    expect(discordTime(ms, "T").text).toBe("14:05:30");
    expect(discordTime(ms, "d").text).toBe("21/11/2026");
    expect(discordTime(ms, "D").text).toBe("21 novembre 2026");
    expect(discordTime(ms, "f").text).toBe("21 novembre 2026 à 14:05");
    expect(discordTime(ms, "F").text).toBe("samedi 21 novembre 2026 à 14:05");
    expect(discordTime(ms, "R", ms + 60_000).text).toBe("il y a 1 minute");
  });
});

describe("duration", () => {
  it("writes short lengths of time", () => {
    const m = 60_000;
    expect(duration(30_000)).toBe("moins d'une minute");
    expect(duration(12 * m)).toBe("12 min");
    expect(duration(125 * m)).toBe("2 h 05");
    expect(duration((3 * 24 + 4) * 60 * m)).toBe("3 j 4 h");
    expect(duration(2 * 24 * 60 * m)).toBe("2 j");
  });
});
