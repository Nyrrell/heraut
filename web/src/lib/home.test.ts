import { describe, expect, it } from "vitest";
import { quietText, rhythmLabel, since, summary } from "./home";
import type { Message } from "./types";

describe("home", () => {
  it("names rhythms", () => {
    const h = 3_600_000;
    expect(rhythmLabel({ every_ms: 30 * 60_000 })).toBe("toutes les 30 min");
    expect(rhythmLabel({ every_ms: h })).toBe("toutes les heures");
    expect(rhythmLabel({ every_ms: 6 * h })).toBe("toutes les 6 h");
    expect(rhythmLabel({ every_ms: 23.8 * h })).toBe("chaque jour");
    expect(rhythmLabel({ every_ms: 7 * 24 * h })).toBe("chaque semaine");
    expect(rhythmLabel({ every_ms: 14 * 24 * h })).toBe("toutes les 2 semaines");
    expect(rhythmLabel({ every_ms: 3 * 24 * h })).toBe("tous les 3 jours");
    expect(rhythmLabel({ every_months: 1 })).toBe("chaque mois");
    expect(rhythmLabel({ every_months: 3 })).toBe("tous les 3 mois");
  });

  it("says how long it has been quiet", () => {
    const now = 1_000 * 3_600_000;
    expect(since(now - 9 * 3_600_000, now)).toBe("9 h");
    expect(since(now - 3 * 24 * 3_600_000, now)).toBe("3 j");
    expect(quietText({ channel_id: 1, last_at: now - 3 * 24 * 3_600_000, every_ms: 24 * 3_600_000, declared: false }, now)).toBe(
      "rien depuis 3 j · d'habitude chaque jour",
    );
    expect(quietText({ channel_id: 1, last_at: now - 45 * 24 * 3_600_000, every_months: 1, declared: true }, now)).toBe(
      "rien depuis 45 j · attendu chaque mois",
    );
    expect(quietText({ channel_id: 1, last_at: now - 40 * 24 * 3_600_000, every_months: 1, declared: true, never: true }, now)).toBe(
      "jamais reçu · attendu chaque mois",
    );
  });

  it("sums a message up in one line", () => {
    const m = { id: 1, channel_id: 1, priority: "normal", content_format: "markdown", created_at: 0 } as Message;
    expect(summary({ ...m, title: "Titre", content: "texte" })).toBe("Titre");
    expect(summary({ ...m, content: "\n**Disque** plein\nsuite" })).toBe("Disque plein");
    expect(summary({ ...m, author_name: "Gatus" })).toBe("Gatus");
  });
});
