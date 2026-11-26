import { describe, expect, it } from "vitest";
import { arrange, categoryIds, move, sameOrder, unchanged } from "./arrange";
import type { Group } from "./model";
import type { Category, ChannelState } from "./types";

const ch = (id: number) => ({ id }) as ChannelState;
const cat = (id: number) => ({ id }) as Category;
const groups: Group[] = [
  { category: null, channels: [ch(1)] },
  { category: cat(10), channels: [ch(2), ch(3), ch(4)] },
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
    expect(arrange(groups, 3, null, 1)).toEqual([1, 3]);
    expect(arrange(groups, 3, null, 99)).toEqual([1, 3]);
  });
  it("moves categories", () => {
    expect(categoryIds(groups)).toEqual([10, 20]);
    expect(move([10, 20, 30], 30, 0)).toEqual([30, 10, 20]); // to the top
    expect(move([10, 20, 30], 10, 3)).toEqual([20, 30, 10]); // to the end
    expect(move([10, 20, 30], 10, 1)).toEqual([10, 20, 30]); // where it was
    expect(sameOrder(move([10, 20, 30], 20, 2), [10, 20, 30])).toBe(true);
  });
  it("tells an order that does not change", () => {
    expect(unchanged(groups, 10, [2, 3, 4])).toBe(true);
    expect(unchanged(groups, 10, [3, 2, 4])).toBe(false);
    expect(unchanged(groups, 20, [3])).toBe(false);
  });
});
