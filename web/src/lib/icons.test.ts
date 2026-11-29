import { describe, expect, it } from "vitest";
import { iconKey, iconURL, isMono, parseIcon } from "./icons";

describe("parseIcon", () => {
  it("reads the names of the four sets, like the server", () => {
    const cases: Record<string, string | null> = {
      "mdi-server": "mdi-server",
      " si-proxmox ": "si-proxmox",
      "sh-sonarr.svg": "sh-sonarr",
      "home-assistant.png": "home-assistant",
      n8n: "n8n",
      ok: null,
      "🔥": null,
      "mdi-Server": null,
      "si-proxmox.svg": null,
      "Mon salon": null,
      "": null,
    };
    for (const [input, want] of Object.entries(cases)) {
      const r = parseIcon(input);
      expect(r ? iconKey(r) : null, input).toBe(want);
    }
  });

  it("tells monochrome icons from logos", () => {
    expect(isMono(parseIcon("mdi-server")!)).toBe(true);
    expect(isMono(parseIcon("si-docker")!)).toBe(true);
    expect(isMono(parseIcon("sh-gatus")!)).toBe(false);
    expect(isMono(parseIcon("sonarr")!)).toBe(false);
    expect(iconURL(parseIcon("sh-gatus.png")!)).toBe("/api/v1/icons/sh-gatus");
  });
});
