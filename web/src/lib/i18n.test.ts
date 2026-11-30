import { describe, expect, it } from "vitest";
import { detect, format } from "./i18n.svelte";
import { en } from "./i18n/en";
import { fr } from "./i18n/fr";

const params = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
const texts = (m: (typeof en)[keyof typeof en] | (typeof fr)[keyof typeof fr]) => (typeof m === "string" ? [m] : [m.one, m.other]);

describe("i18n", () => {
  it("picks the first language it has, English otherwise", () => {
    expect(detect(["fr-FR", "en-US"])).toBe("fr");
    expect(detect(["de-DE", "fr"])).toBe("fr");
    expect(detect(["en-GB", "fr-FR"])).toBe("en");
    expect(detect(["de-DE"])).toBe("en");
    expect(detect([])).toBe("en");
  });

  it("fills parameters and plurals by the language's rules", () => {
    const unread = { one: "{count} unread", other: "{count} unread" };
    expect(format("en", "Server {version}", { version: "v1" })).toBe("Server v1");
    expect(format("en", "{missing} stays", {})).toBe("{missing} stays");
    const m = { one: "{count} non lu", other: "{count} non lus" };
    expect(format("fr", m, { count: 0 })).toBe("0 non lu");
    expect(format("fr", m, { count: 1 })).toBe("1 non lu");
    expect(format("fr", m, { count: 2 })).toBe("2 non lus");
    expect(format("en", { one: "{count} message", other: "{count} messages" }, { count: 0 })).toBe("0 messages");
    expect(format("en", unread, { count: 1 })).toBe("1 unread");
  });

  it("has the same keys, forms and parameters in French", () => {
    expect(Object.keys(fr).sort()).toEqual(Object.keys(en).sort());
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      const a = en[key];
      const b = fr[key];
      expect(typeof b, key).toBe(typeof a);
      const pa = texts(a).map(params);
      const pb = texts(b).map(params);
      expect(pb, key).toEqual(pa);
    }
  });
});
