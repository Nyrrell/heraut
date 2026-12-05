// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { apply, cssFor, DEFAULT_APPEARANCE, normalize } from "./appearance";

describe("appearance", () => {
  it("drops unknown values", () => {
    expect(normalize(null)).toEqual(DEFAULT_APPEARANCE);
    expect(
      normalize({ theme: "sepia", tinted: "cards", density: "huge", text: "large", tones: { error: "#AA0000", info: "blue", x: "#000000" } }),
    ).toEqual({
      theme: "auto",
      tinted: "cards",
      density: "normal",
      text: "large",
      tones: { error: "#aa0000" },
    });
  });
  it("maps to CSS", () => {
    const { data, vars } = cssFor({ theme: "light", tinted: "flush", density: "compact", text: "small", tones: { success: "#00ff00" } });
    expect(data).toEqual({ theme: "light", tinted: "flush" });
    expect(vars).toEqual({ "--text-scale": "93.75%", "--density": "0.55", "--tone-success": "#00ff00" });
  });
  it("gives a forced theme's colour to the browser bars", () => {
    document.head.innerHTML =
      '<meta name="theme-color" content="" media="(prefers-color-scheme: dark)"><meta name="theme-color" content="" media="(prefers-color-scheme: light)">';
    const metas = () => [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')].map((m) => m.content);
    apply({ ...DEFAULT_APPEARANCE, tones: {} });
    expect(metas()).toEqual(["#0b101b", "#edf1f6"]);
    apply({ ...DEFAULT_APPEARANCE, theme: "light", tones: {} });
    expect(metas()).toEqual(["#edf1f6", "#edf1f6"]);
    expect(document.documentElement.dataset.theme).toBe("light");
  });
});
