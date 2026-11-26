import { describe, expect, it } from "vitest";
import { commits, direction } from "./swipe";

describe("swipe", () => {
  it("tells a swipe from a scroll", () => {
    expect(direction(4, 3, 1)).toBeNull();
    expect(direction(30, 5, 1)).toBe("swipe");
    expect(direction(-30, 5, -1)).toBe("swipe");
    expect(direction(-30, 5, 1)).toBe("other"); // the other way
    expect(direction(12, 30, 1)).toBe("other"); // a scroll
    expect(direction(20, 15, 1)).toBe("other"); // too slanted
  });
  it("goes on when far or quick enough", () => {
    expect(commits(140, 390, 0.1)).toBe(true);
    expect(commits(100, 390, 0.1)).toBe(false);
    expect(commits(60, 390, 0.8)).toBe(true);
    expect(commits(30, 390, 0.8)).toBe(false);
  });
});
