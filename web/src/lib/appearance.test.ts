// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { apply, contrast, cssFor, DEFAULT_APPEARANCE, normalize, THEME_BG } from "./appearance";

describe("appearance", () => {
  it("drops unknown values", () => {
    expect(normalize(null)).toEqual(DEFAULT_APPEARANCE);
    expect(
      normalize({ theme: "sepia", tinted: "cards", density: "huge", text: "large", tones: { error: "#AA0000", info: "blue", x: "#000000" } }),
    ).toEqual({
      theme: "auto",
      density: "normal",
      text: "large",
      tones: { error: "#aa0000" },
      tonesLight: {},
    });
  });
  it("maps to CSS", () => {
    const { data, vars } = cssFor({
      theme: "light",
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
    });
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
