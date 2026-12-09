import { describe, expect, it } from "vitest";

import {
  getProvenancePresentation,
  getProvenanceSources,
  hasInferredProvenance,
  isUnknownProvenance,
} from "../../src/lib/provenanceUtils.js";

describe("provenance utils", () => {
  it("treats inferred provenance distinctly from evidence-backed provenance", () => {
    const inferred = {
      sources: ["inferred", "event:event-1"],
    };
    const evidenceBacked = {
      sources: ["event:event-1", "receipt:artifact-1"],
    };

    expect(hasInferredProvenance(inferred)).toBe(true);
    expect(hasInferredProvenance(evidenceBacked)).toBe(false);
  });

  it("normalizes missing sources and returns deterministic presentation data", () => {
    expect(getProvenanceSources(undefined)).toEqual([]);
    expect(isUnknownProvenance(undefined)).toBe(true);
    expect(isUnknownProvenance({ sources: [] })).toBe(true);
    expect(isUnknownProvenance({ sources: ["event:event-1"] })).toBe(false);

    expect(getProvenancePresentation(undefined)).toEqual({
      unknown: true,
      inferred: false,
      title: "No provenance",
      toneClass: "border-line bg-sunken text-secondary",
    });

    expect(getProvenancePresentation({ sources: ["inferred"] })).toEqual({
      unknown: false,
      inferred: true,
      title: "Inferred provenance",
      toneClass: "border-warn bg-warn-soft text-warn-text",
    });

    expect(getProvenancePresentation({ sources: ["event:event-1"] })).toEqual({
      unknown: false,
      inferred: false,
      title: "Evidence-backed provenance",
      toneClass: "border-ok bg-ok-soft text-ok-text",
    });
  });
});
