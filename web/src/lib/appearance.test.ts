// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { ACCENTS, apply, contrast, cssFor, DEFAULT_APPEARANCE, normalize, THEME_BG } from "./appearance";

describe("appearance", () => {
  it("drops unknown values", () => {
    expect(normalize(null)).toEqual(DEFAULT_APPEARANCE);
    expect(
      normalize({ theme: "sepia", accent: "orange", tinted: "cards", density: "huge", text: "large", tones: { error: "#AA0000", info: "blue", x: "#000000" } }),
    ).toEqual({
      theme: "auto",
      accent: "neutral",
      density: "normal",
      text: "large",
      tones: { error: "#aa0000" },
      tonesLight: {},
    });
  });
  it("maps to CSS", () => {
    const { data, vars } = cssFor({
      theme: "light",
      accent: "emerald",
      density: "compact",
      text: "small",
      tones: { success: "#00ff00" },
      tonesLight: { info: "#000080" },
    });
    expect(data).toEqual({ theme: "light" });
    expect(vars).toEqual({
      "--text-scale": "93.75%",
      "--density": "0.55",
      "--tone-success": "light-dark(#1d7f47, #00ff00)",
      "--tone-info": "light-dark(#000080, #8fb3ff)",
      "--accent": "light-dark(#00755e, #3ccfae)",
      "--accent-text": "light-dark(#ffffff, #0f1522)",
    });
    expect(cssFor(DEFAULT_APPEARANCE).vars["--accent"]).toBeUndefined();
  });
  it("keeps every accent readable", () => {
    for (const [name, c] of Object.entries(ACCENTS)) {
      expect(contrast(c.dark, THEME_BG.dark), `${name} on dark`).toBeGreaterThanOrEqual(4.5);
      expect(contrast(c.light, THEME_BG.light), `${name} on light`).toBeGreaterThanOrEqual(4.5);
      expect(contrast(c.textDark, c.dark), `text on ${name}, dark`).toBeGreaterThanOrEqual(4.5);
      expect(contrast(c.textLight, c.light), `text on ${name}, light`).toBeGreaterThanOrEqual(4.5);
    }
  });
  it("measures contrast", () => {
    expect(contrast("#000000", "#ffffff")).toBeCloseTo(21, 0);
    expect(contrast("#62d394", THEME_BG.dark)).toBeGreaterThan(4.5);
  });
  it("gives a forced theme's colour to the browser bars", () => {
    document.head.innerHTML =
      '<meta name="theme-color" content="" media="(prefers-color-scheme: dark)"><meta name="theme-color" content="" media="(prefers-color-scheme: light)">';
    const metas = () => [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')].map((m) => m.content);
    apply({ ...DEFAULT_APPEARANCE, tones: {}, tonesLight: {} });
    expect(metas()).toEqual(["#0b101b", "#edf1f6"]);
    apply({ ...DEFAULT_APPEARANCE, theme: "light", tones: {}, tonesLight: {} });
    expect(metas()).toEqual(["#edf1f6", "#edf1f6"]);
    expect(document.documentElement.dataset.theme).toBe("light");
  });
});
