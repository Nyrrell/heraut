import { describe, expect, it } from "vitest";
import { cssFor, DEFAULT_APPEARANCE, normalize } from "./appearance";

describe("appearance", () => {
  it("drops unknown values", () => {
    expect(normalize(null)).toEqual(DEFAULT_APPEARANCE);
    expect(normalize({ tinted: "cards", density: "huge", text: "large", tones: { error: "#AA0000", info: "blue", x: "#000000" } })).toEqual({
      tinted: "cards",
      density: "normal",
      text: "large",
      tones: { error: "#aa0000" },
    });
  });
  it("maps to CSS", () => {
    const { data, vars } = cssFor({ tinted: "flush", density: "compact", text: "small", tones: { success: "#00ff00" } });
    expect(data).toEqual({ tinted: "flush" });
    expect(vars).toEqual({ "--text-scale": "93.75%", "--density": "0.55", "--tone-success": "#00ff00" });
  });
});
