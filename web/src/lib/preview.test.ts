import { describe, expect, it } from "vitest";
import { EXAMPLES, reformat, remoteImages } from "./preview";
import type { Message } from "./types";

const base: Message = { id: 0, channel_id: 0, priority: "normal", content_format: "markdown", embeds: [], created_at: 0 } as unknown as Message;

describe("preview", () => {
  it("has valid examples", () => {
    for (const ex of Object.values(EXAMPLES)) expect(reformat(ex)).toBe(ex);
  });
  it("reformats JSON, refuses the rest", () => {
    expect(reformat('{"a":1}')).toBe('{\n  "a": 1\n}');
    expect(reformat("{")).toBeNull();
  });
  it("counts the remote images it cannot show", () => {
    const o = "https://heraut.example";
    const m = {
      ...base,
      author_icon: "https://cdn.example/a.png",
      embeds: [{ image: { url: "https://cdn.example/i.png" }, thumbnail: { url: o + "/api/v1/blobs/x" } }],
    } as Message;
    expect(remoteImages(m, o)).toBe(2);
    expect(remoteImages(base, o)).toBe(0);
  });
});
