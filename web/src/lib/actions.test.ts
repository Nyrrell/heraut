import { i18n } from "./i18n.svelte";
import { describe, expect, it } from "vitest";
import { actionState, doneLabel } from "./actions";

describe("doneLabel", () => {
  const now = new Date(2026, 10, 27, 15, 0);
  it("says when", () => {
    expect(doneLabel(new Date(2026, 10, 27, 10, 32).getTime(), now)).toBe("Fait à 10:32");
    expect(doneLabel(new Date(2026, 10, 26, 10, 32).getTime(), now)).toBe("Fait hier à 10:32");
    expect(doneLabel(new Date(2026, 2, 3, 10, 32).getTime(), now)).toBe("Fait le 3 mars à 10:32");
    i18n.lang = "en";
    expect(doneLabel(new Date(2026, 10, 26, 10, 32).getTime(), now)).toBe("Done yesterday at 10:32");
    expect(doneLabel(new Date(2026, 2, 3, 10, 32).getTime(), now)).toBe("Done on March 3 at 10:32");
  });
});

describe("actionState", () => {
  const a = { label: "Go", type: "http" as const };
  it("orders the states", () => {
    expect(actionState({ ...a, done_at: 1 }, true, true)).toBe("done");
    expect(actionState({ ...a, error: "HTTP 500" }, true, false)).toBe("running");
    expect(actionState({ ...a, error: "HTTP 500" }, false, true)).toBe("confirm");
    expect(actionState({ ...a, error: "HTTP 500" }, false, false)).toBe("failed");
    expect(actionState(a, false, false)).toBe("idle");
  });
});
