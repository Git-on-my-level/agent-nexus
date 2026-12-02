import { describe, expect, it } from "vitest";
import {
  askLintFields,
  findingRows,
  findingText,
  lintChip,
  normalizeLint,
} from "../../src/lib/askLint.js";
import {
  effectLabel,
  isShadow,
  liveAllowed,
  matcherSentence,
  orList,
  previewSummary,
} from "../../src/lib/rulingMatcher.js";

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

  it("counts warnings, never the information-only skip note", () => {
    expect(lintChip(normalizeLint(raw))).toEqual({
      label: "2 policy warnings",
      tone: "warn",
      count: 2,
    });
    const onlySkip = normalizeLint({
      findings: [finding("recently_skipped", { severity: "info" })],
    });
    expect(lintChip(onlySkip)).toMatchObject({
      label: "1 policy note",
      tone: "neutral",
    });
    expect(lintChip(null)).toBeNull();
  });

  it("speaks plainly, with the filer's own words beside each finding", () => {
    const fields = askLintFields({
      lint: raw,
      why_different: "The earlier ask was about staging.",
      lint_waivers: [
        { code: "missing_by", reason: "No deadline until the vendor replies." },
        { code: "", reason: "dropped" },
      ],
    });
    expect(fields.whyDifferent).toBe("The earlier ask was about staging.");
    expect(fields.lintWaivers).toHaveLength(1);
    const rows = findingRows(fields.lint, fields);
    expect(rows.map((row) => row.text)).toEqual([
      "No deadline was given.",
      "Looks like another open ask from the same filer.",
      "You recently skipped a similar ask.",
    ]);
    expect(rows[0]).toMatchObject({
      note: "No deadline until the vendor replies.",
      explained: true,
    });
    expect(rows[1].explained).toBe(true);
    expect(rows[2]).toMatchObject({ skipped: true, info: true });
    for (const row of rows) expect(row.text).not.toMatch(/_/);
    // An unknown code falls back to core's sentence, never the code.
    expect(
      findingText({ code: "new_rule", message: "Do the new thing." }),
    ).toBe("Do the new thing.");
  });
});

describe("a ruling's matcher read aloud", () => {
  const matcher = {
    predicates: [
      { field: "by", op: "in", value: ["codex", "hermes"] },
      { field: "topic", op: "eq", value: "workflow-edit" },
      { field: "repo", op: "glob", value: "BasedHardware/*" },
    ],
    regex: "(?i)\\b(publish|release)\\b",
    effect: "surface",
    mode: "shadow",
  };

  it("says who, about what, where, and what it does", () => {
    expect(matcherSentence(matcher)).toBe(
      "When codex or hermes asks about workflow-edit in a BasedHardware/* repo and the title mentions publish or release, remind them that this ruling already covers it.",
    );
    expect(
      matcherSentence({
        predicates: [
          { field: "by", op: "eq", value: "config-judge" },
          { field: "topic", op: "eq", value: "config-merge" },
        ],
        effect: "tell",
      }),
    ).toBe(
      "When config-judge asks about config-merge, turn the ask into an FYI for you instead of a decision.",
    );
    expect(
      matcherSentence({
        predicates: [
          { field: "topic", op: "eq", value: "ui-approval" },
          { field: "resource_kind", op: "has", value: "preview" },
          { field: "stakes.irreversible", op: "eq", value: false },
          { field: "facets.env", op: "in", value: ["prod", "staging"] },
        ],
        regex: "deploy.*now",
        regex_field: "action",
        effect: "answer",
        answer: "Merge",
      }),
    ).toBe(
      "When anyone asks about ui-approval with a preview link that can be undone with env one of prod or staging and the recommended action matches the pattern “deploy.*now”, answer “Merge” for you.",
    );
    expect(matcherSentence({ predicates: [] })).toBe("");
    expect(orList(["a", "b", "c"])).toBe("a, b or c");
  });

  it("knows its mode, its effect, and whether the preferences allow it live", () => {
    expect(isShadow(matcher)).toBe(true);
    expect(isShadow({ ...matcher, mode: "live" })).toBe(false);
    expect(effectLabel({ effect: "tell" })).toBe("Turns into an FYI");
    const off = { rulings: { auto_resolve: "off" } };
    expect(liveAllowed(matcher, off).ok).toBe(true);
    expect(liveAllowed({ effect: "tell" }, off).ok).toBe(false);
    expect(
      liveAllowed(
        { ...matcher, expires_at: "2026-11-30T00:00:00Z" },
        off,
        Date.UTC(2026, 11, 1),
      ),
    ).toMatchObject({
      ok: false,
      reason: expect.stringContaining("has expired"),
    });
    const expires_at = "2027-01-01T00:00:00Z";
    const now = Date.UTC(2026, 11, 1);
    const tell = { rulings: { auto_resolve: "tell" } };
    const answer = { rulings: { auto_resolve: "answer_reversible" } };
    expect(liveAllowed({ effect: "tell", expires_at }, tell, now).ok).toBe(
      true,
    );
    expect(
      liveAllowed({ effect: "answer", expires_at }, tell, now).reason,
    ).toMatch(/answer for you/);
    for (const effect of ["tell", "answer"]) {
      expect(liveAllowed({ effect }, answer, now).reason).toMatch(
        /valid expiry/,
      );
      expect(liveAllowed({ effect, expires_at: "bad" }, answer, now).ok).toBe(
        false,
      );
      expect(liveAllowed({ effect, expires_at }, answer, now).ok).toBe(true);
    }
  });

  it("summarizes the frozen history preview", () => {
    expect(
      previewSummary({
        window: "90d",
        scanned: 212,
        matched: 12,
        share: 0.057,
        by_outcome: { skipped: 7, answered: 5, expired: 0 },
        answer_agreement: null,
        open_now: 2,
        examples: ["a", "b", "c", "d", "e", "f"],
      }),
    ).toEqual({
      headline: "Matched 12 of the last 212 asks (6%) over 90 days.",
      outcomes: "5 answered, 7 skipped",
      agreement: "",
      openNow: "2 open asks would be affected right now.",
      examples: ["a", "b", "c", "d", "e"],
    });
    expect(
      previewSummary({ scanned: 10, matched: 9, answer_agreement: 0.9 }),
    ).toMatchObject({
      agreement: "This answer matches 90% of past answers.",
      openNow: "No open asks would be affected right now.",
    });
    expect(previewSummary(null)).toBeNull();
  });
});
