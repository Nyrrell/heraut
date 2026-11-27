import { describe, expect, it } from "vitest";
import { dayAt, layout, PAD, pointAt, yAt } from "./timeline";

const day = (date: string, count: number, first_id = 1) => ({ date, count, first_id });
const now = new Date(2026, 10, 27);

describe("timeline", () => {
  it("labels days on a short history, months on a long one", () => {
    const short = layout([day("2026-11-25", 10), day("2026-11-26", 10)], 220, now);
    expect(short.labels.map((l) => l.text)).toEqual(["25 nov.", "26 nov."]);
    expect(short.labels.map((l) => l.y)).toEqual([PAD, 110]);
    const long = layout([day("2025-12-01", 5), day("2026-01-03", 5), day("2026-02-01", 5), day("2026-11-01", 5)], 400, now);
    expect(long.labels.map((l) => l.text)).toEqual(["déc. 25", "janv.", "févr.", "nov."]);
  });

  it("drops labels too close together", () => {
    const l = layout([day("2026-11-01", 100), day("2026-11-02", 1), day("2026-11-03", 100)], 220, now);
    expect(l.labels.map((x) => x.text)).toEqual(["1 nov.", "2 nov."]);
  });

  it("finds the day under a point, and places one", () => {
    const l = layout([day("2026-11-25", 10), day("2026-11-26", 30)], 220, now);
    expect(dayAt(l, 220, PAD)).toBe(0);
    expect(dayAt(l, 220, 55)).toBe(0);
    expect(dayAt(l, 220, 70)).toBe(1);
    expect(dayAt(l, 220, 500)).toBe(1);
    expect(yAt(l, 220, 1, 0)).toBe(60);
    expect(yAt(l, 220, 1, 1)).toBe(210);
    expect(pointAt(l, 220, 60)).toEqual({ day: 1, fraction: 0 });
    expect(pointAt(l, 220, 135)).toEqual({ day: 1, fraction: 0.5 });
    expect(pointAt(l, 220, 35)).toEqual({ day: 0, fraction: 0.5 });
    expect(pointAt(l, 220, 500)).toEqual({ day: 1, fraction: 1 });
  });
});
