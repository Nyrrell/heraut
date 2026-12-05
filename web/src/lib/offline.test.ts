import { describe, expect, it } from "vitest";
import { MAX_AGE, usable } from "./offline";
import type { State } from "./model";

describe("usable", () => {
  const state = {} as State;
  const now = 1_800_000_000_000;
  it("shows a recent copy", () => {
    expect(usable({ v: 1, at: now - 1000, state }, now)).toBe(state);
    expect(usable({ v: 1, at: now - MAX_AGE, state }, now)).toBe(state);
  });
  it("drops a copy saved too long ago, or with no date", () => {
    expect(usable({ v: 1, at: now - MAX_AGE - 1, state }, now)).toBeNull();
    expect(usable({ v: 1, state }, now)).toBeNull();
    expect(usable(undefined, now)).toBeNull();
  });
  it("drops a copy dated in the future (clock moved back)", () => {
    expect(usable({ v: 1, at: now + 3_600_000, state }, now)).toBeNull();
  });
});
