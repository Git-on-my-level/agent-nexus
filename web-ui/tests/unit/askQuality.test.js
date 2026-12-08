import { describe, expect, it } from "vitest";
import { normalizeAskPresentation } from "$lib/briefOutcome.js";
import { rulesProblem, normalizeRules } from "$lib/askPolicy.js";
import { itemVerdicts, setItemVerdicts } from "$lib/decisionChecklist.js";

describe("ask quality presentation", () => {
  it("keeps checklist items, sources and a moot flag", () => {
    const got = normalizeAskPresentation({
      items: [
        { id: "pay-1", label: "Pay the vendor", recommendation: "approve" },
        { id: "", label: "Dropped" },
      ],
      checked_sources: [{ ref: "card:budget", note: "Open balance" }],
      missing_context: "The bank export is not on the card.",
      possibly_moot: {
        flagged: true,
        reason: "Ada decided this.",
        code: "subject_decided",
      },
    });
    expect(got.items).toEqual([
      {
        id: "pay-1",
        label: "Pay the vendor",
        summary: "",
        impact: "",
        recommendation: "approve",
      },
    ]);
    expect(got.checkedSources).toEqual([
      { ref: "card:budget", note: "Open balance" },
    ]);
    expect(got.missingContext).toBe("The bank export is not on the card.");
    expect(got.possiblyMoot).toEqual({
      flagged: true,
      reason: "Ada decided this.",
      code: "subject_decided",
    });
  });

  it("stores a complete checklist only", () => {
    setItemVerdicts("inbox:1", [{ id: "pay-1", verdict: "approve" }]);
    expect(itemVerdicts("inbox:1")).toEqual([
      { id: "pay-1", verdict: "approve" },
    ]);
    setItemVerdicts("inbox:1", null);
    expect(itemVerdicts("inbox:1")).toBeNull();
  });
});

describe("ask policy quality fields", () => {
  it("accepts the warn fallback and drops an empty quality", () => {
    expect(rulesProblem({ lint: { quality: "warn" } })).toBe("");
    expect(
      normalizeRules({ lint: { quality: "" } }).lint.quality,
    ).toBeUndefined();
    expect(
      rulesProblem({
        lint: { hook: { url: "https://lint.example/hook", mode: "warn" } },
        routing: { ops_agent: "actor:ops" },
        ask: { provenance: "require" },
      }),
    ).toBe("");
  });

  it("rejects an unknown quality code override only when the code is unknown", () => {
    expect(rulesProblem({ lint: { rules: { vague_plural: "off" } } })).toBe("");
    expect(rulesProblem({ lint: { rules: { not_a_rule: "off" } } })).toMatch(
      /isn’t a policy setting/,
    );
  });
});
