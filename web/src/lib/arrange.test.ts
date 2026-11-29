import { describe, expect, it } from "vitest";
import { arrange, move, placeTop, sameOrder, topLevel, topUnchanged, unchanged } from "./arrange";
import type { Group } from "./model";
import type { Category, ChannelState } from "./types";

const ch = (id: number) => ({ id }) as ChannelState;
const cat = (id: number) => ({ id }) as Category;
const groups: Group[] = [
  { category: null, channels: [ch(1)] },
  { category: cat(10), channels: [ch(2), ch(3), ch(4)] },
  { category: null, channels: [ch(5), ch(6)] },
  { category: cat(20), channels: [] },
];

describe("arrange", () => {
  it("moves within a category", () => {
    expect(arrange(groups, 2, 10, 3)).toEqual([3, 4, 2]); // to the end
    expect(arrange(groups, 4, 10, 0)).toEqual([4, 2, 3]); // to the top
    expect(arrange(groups, 2, 10, 2)).toEqual([3, 2, 4]); // after 3
    expect(arrange(groups, 3, 10, 1)).toEqual([2, 3, 4]); // where it was
  });
  it("moves into another category", () => {
    expect(arrange(groups, 1, 10, 1)).toEqual([2, 1, 3, 4]);
    expect(arrange(groups, 3, 20, 0)).toEqual([3]);
  });
  it("lists the top level", () => {
    expect(topLevel(groups)).toEqual([{ channel: 1 }, { category: 10 }, { channel: 5 }, { channel: 6 }, { category: 20 }]);
  });
  it("moves categories among channels without one", () => {
    expect(placeTop(groups, { category: 20 }, 0)).toEqual([
      { category: 20 }, { channel: 1 }, { category: 10 }, { channel: 5 }, { channel: 6 },
    ]);
    expect(placeTop(groups, { category: 10 }, 5)).toEqual([
      { channel: 1 }, { channel: 5 }, { channel: 6 }, { category: 20 }, { category: 10 },
    ]);
    expect(topUnchanged(groups, placeTop(groups, { category: 10 }, 2))).toBe(true); // where it was
  });
  it("takes a channel out of its category", () => {
    // 3 goes between 10 and 5; 1 goes last.
    expect(placeTop(groups, { channel: 3 }, 2)).toEqual([
      { channel: 1 }, { category: 10 }, { channel: 3 }, { channel: 5 }, { channel: 6 }, { category: 20 },
    ]);
    expect(placeTop(groups, { channel: 1 }, 5)).toEqual([
      { category: 10 }, { channel: 5 }, { channel: 6 }, { category: 20 }, { channel: 1 },
    ]);
  });
  it("moves in a list", () => {
    expect(move([10, 20, 30], 30, 0)).toEqual([30, 10, 20]); // to the top
    expect(move([10, 20, 30], 10, 3)).toEqual([20, 30, 10]); // to the end
    expect(sameOrder(move([10, 20, 30], 20, 2), [10, 20, 30])).toBe(true);
  });
  it("tells an order that does not change", () => {
    expect(unchanged(groups, 10, [2, 3, 4])).toBe(true);
    expect(unchanged(groups, 10, [3, 2, 4])).toBe(false);
    expect(unchanged(groups, 20, [3])).toBe(false);
  });
});
