import { describe, expect, it } from "vitest";
import { askLintFields, normalizeLint } from "../../src/lib/askLint.js";

const finding = (code, extra = {}) => ({
  code,
  severity: "error",
  level: "warn",
  message: `core text for ${code}`,
  ...extra,
});

describe("policy findings on a filed ask", () => {
  const raw = {
    policy_version: 3,
    mode: "warn",
    blocked: false,
    findings: [
      finding("missing_by"),
      finding("possible_duplicate", {
        waived: true,
        fix: { refs: ["event:ask-1", "card:not-an-ask"] },
      }),
      finding("recently_skipped", { severity: "info" }),
      { severity: "warn" },
    ],
  };

  it("normalizes findings and drops what it cannot name", () => {
    const lint = normalizeLint(raw);
    expect(lint.policyVersion).toBe(3);
    expect(lint.findings.map((row) => row.code)).toEqual([
      "missing_by",
      "possible_duplicate",
      "recently_skipped",
    ]);
    expect(lint.findings[1]).toMatchObject({
      waived: true,
      refs: ["event:ask-1"],
    });
    expect(normalizeLint({ findings: [] })).toBeNull();
    expect(normalizeLint(null)).toBeNull();
  });

  it("normalizes filer notes and waivers alongside lint findings", () => {
    const fields = askLintFields({
      lint: raw,
      why_different: "The earlier ask was about staging.",
      lint_waivers: [
        { code: "missing_by", reason: "No deadline until the vendor replies." },
        { code: "", reason: "dropped" },
      ],
    });
    expect(fields.whyDifferent).toBe("The earlier ask was about staging.");
    expect(fields.lintWaivers).toEqual([
      { code: "missing_by", reason: "No deadline until the vendor replies." },
    ]);
    expect(fields.lint.findings).toHaveLength(3);
  });
});
