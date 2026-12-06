import { describe, expect, it } from "vitest";
import { docsUrl, notesUrl } from "./about";

describe("about links", () => {
  it("documentation in the interface's language", () => {
    expect(docsUrl("fr")).toBe("https://nyrrell.github.io/heraut/fr/");
    expect(docsUrl("en")).toBe("https://nyrrell.github.io/heraut/");
  });
  it("notes of the release, else all of them", () => {
    expect(notesUrl("v0.7.6")).toBe("https://github.com/Nyrrell/heraut/releases/tag/v0.7.6");
    expect(notesUrl("v0.7.6-2-gabc1234")).toBe("https://github.com/Nyrrell/heraut/releases");
    expect(notesUrl("dev")).toBe("https://github.com/Nyrrell/heraut/releases");
  });
});
