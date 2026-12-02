import { describe, expect, it, vi } from "vitest";
import {
  approvalLinkRequired,
  draftDirty,
  draftEdited,
  draftFromPolicy,
  editBody,
  enforcesAnything,
  normalizeRules,
  parseRules,
  rulesProblem,
  sameRules,
  soloFounderPreset,
  stableJson,
  strictness,
  withApprovalLink,
  withEnforceFrom,
  withStrictness,
  withWordCap,
  wordCap,
} from "../../src/lib/askPolicy.js";
import {
  notesChanged,
  notesDiff,
  policyDay,
  ruleSentences,
  rulesDiff,
} from "../../src/lib/askPolicyDiff.js";
import {
  POLICY_CONFIRM,
  POLICY_EDIT,
  POLICY_REJECT,
  editLanded,
  sendAskPolicyMutation,
} from "../../src/lib/askPolicySend.js";

const NOW = Date.parse("2026-12-01T10:00:00Z");
const preset = soloFounderPreset(NOW);

describe("the solo-founder preset", () => {
  it("matches `anx policy init --preset solo-founder`", () => {
    expect(preset.lint).toEqual({
      mode: "warn",
      enforce_after: "2026-12-23",
      rules: { review_link_required: "enforce", possible_duplicate: "enforce" },
    });
    expect(preset.ask.require).toEqual([
      "topic",
      "by",
      "default",
      "recommendation",
    ]);
    expect(preset.rulings.auto_resolve).toBe("off");
    expect(rulesProblem(preset)).toBe("");
  });
});

describe("the three plain controls", () => {
  it("set strictness and the enforce date without touching other rules", () => {
    const strict = withStrictness(preset, "enforce");
    expect(strictness(strict)).toBe("enforce");
    expect(strict.ask).toEqual(preset.ask);
    expect(strictness({})).toBe("off");
    expect(withEnforceFrom(strict, "").lint.enforce_after).toBeUndefined();
    expect(withEnforceFrom(strict, "2027-01-04").lint.enforce_after).toBe(
      "2027-01-04",
    );
    expect(preset.lint.mode).toBe("warn");
  });

  it("ties “always require a link” to approvals and enforcement", () => {
    expect(approvalLinkRequired(preset)).toBe(true);
    const off = withApprovalLink(preset, false);
    expect(approvalLinkRequired(off)).toBe(false);
    expect(off.lint.rules).toEqual({
      possible_duplicate: "enforce",
      review_link_required: "off",
    });
    expect(off.ask.review_link.required_for).toBe("approval");
    const inherited = { schema: 1, lint: { mode: "enforce" } };
    expect(approvalLinkRequired(inherited)).toBe(true);
    expect(approvalLinkRequired(withApprovalLink(inherited, false))).toBe(
      false,
    );
    const back = withApprovalLink(
      { schema: 1, ask: { review_link: { required_for: "none" } }, lint: {} },
      true,
    );
    expect(back.ask.review_link.required_for).toBe("approval");
    expect(back.lint.rules).toEqual({ review_link_required: "enforce" });
    expect(enforcesAnything(back)).toBe(true);
    expect(
      withApprovalLink({ schema: 1, lint: { mode: "warn" } }, false).lint,
    ).toEqual({ mode: "warn", rules: { review_link_required: "off" } });
  });

  it("caps words, and an empty cap removes the limit", () => {
    expect(wordCap(withWordCap(preset, "180"))).toBe(180);
    expect(withWordCap(preset, "").ask.max_words).toBeUndefined();
    expect(wordCap(withWordCap(preset, 99999))).toBe(10000);
  });
});

describe("hand-edited rules", () => {
  it("names the first problem in plain words", () => {
    expect(parseRules("{").error).toMatch(/^This isn’t valid JSON\./);
    expect(parseRules("[]").error).toBe("The rules must be one JSON object.");
    expect(parseRules('{"schema":2}').error).toBe("schema. Use one of 1.");
    expect(parseRules('{"schema":1,"extra":{}}').error).toBe(
      "extra isn’t a policy setting.",
    );
    expect(
      parseRules('{"schema":1,"lint":{"rules":{"made_up":"warn"}}}').error,
    ).toBe("lint.rules.made_up isn’t a policy setting.");
    expect(
      parseRules('{"schema":1,"lint":{"enforce_after":"soon"}}').error,
    ).toBe("lint.enforce_after. Enter a real date in YYYY-MM-DD form.");
    expect(parseRules('{"schema":1,"ask":{"max_words":1.5}}').error).toMatch(
      /ask\.max_words.*whole number/,
    );
    expect(parseRules(JSON.stringify(preset))).toEqual({
      rules: preset,
      error: "",
    });
  });

  it.each([
    [{ lint: null }, "lint must be an object"],
    [
      { ask: { review_link: { required_for: "approval", extra: false } } },
      "ask.review_link.extra",
    ],
    [{ lint: { enforce_after: "2026-02-29" } }, "lint.enforce_after"],
    [{ ask: { max_by: "366d" } }, "ask.max_by"],
    [{ ask: { require: ["topic", "topic"] } }, "ask.require"],
    [
      { lint: { waivable: { recently_skipped: "yes" } } },
      "lint.waivable.recently_skipped",
    ],
    [{ rulings: { max_active_matchers: 0 } }, "rulings.max_active_matchers"],
  ])("keeps an invalid nested setting inline (%j)", (section, message) => {
    const result = parseRules(JSON.stringify({ schema: 1, ...section }));
    expect(result.rules).toBeNull();
    expect(result.error).toContain(message);
  });

  it("orders keys away before comparing", () => {
    expect(stableJson({ b: 1, a: [{ d: 2, c: 3 }] })).toBe(
      stableJson({ a: [{ c: 3, d: 2 }], b: 1 }),
    );
  });

  it("compares rules the way core stores them", () => {
    // What core returns for {"schema":1,"lint":{"mode":"warn"}}.
    const stored = {
      schema: 1,
      ask: { review_link: { required_for: "approval" }, batching: {} },
      lint: { mode: "warn" },
      rulings: {
        auto_resolve: "off",
        max_history_share: 0.25,
        min_agreement: 0.8,
        max_active_matchers: 200,
      },
      learning: { agents_may_propose: true },
    };
    expect(sameRules({ schema: 1, lint: { mode: "warn" } }, stored)).toBe(true);
    expect(
      sameRules({ ...stored, ask: { ...stored.ask, max_words: 0 } }, stored),
    ).toBe(true);
    expect(sameRules({ schema: 1, lint: { mode: "enforce" } }, stored)).toBe(
      false,
    );
    expect(normalizeRules(preset)).toEqual(preset);
  });
});

describe("drafts", () => {
  const active = { version: 3, rules: preset, notes_md: "Lead with it." };

  it("knows untouched from edited and dirty", () => {
    const draft = draftFromPolicy(active);
    expect(draft.base_version).toBe(3);
    expect(draftEdited(draft)).toBe(false);
    expect(draftDirty(draft, active)).toBe(false);
    const typed = { ...draft, notes_md: "Lead with it. Be brief." };
    expect(draftEdited(typed)).toBe(true);
    expect(draftDirty(typed, active)).toBe(true);
    const json = { ...draft, rules_text: "{" };
    expect(draftEdited(json)).toBe(true);
    expect(() => editBody(json)).toThrow(/valid JSON/);
  });

  it("builds the PUT body from the Advanced text, with the base it was edited from", () => {
    const draft = {
      ...draftFromPolicy(active),
      change_note: "  Shorter asks ",
      rules_text: JSON.stringify(withWordCap(preset, 120)),
    };
    expect(editBody(draft)).toEqual({
      base_version: 3,
      rules: withWordCap(preset, 120),
      notes_md: "Lead with it.",
      change_note: "Shorter asks",
    });
  });
});

describe("rules as sentences and their diff", () => {
  it("reads a policy aloud", () => {
    const text = ruleSentences(preset).map((row) => row.text);
    expect(text).toContain(
      "Every ask needs a topic, a deadline, a default answer and a recommendation.",
    );
    expect(text).toContain("Approvals need a link to what you’d approve.");
    expect(text).toContain("Asks stay under 250 words.");
    expect(text).toContain("Approvals without a link are sent back.");
    expect(text).toContain("Repeat asks are sent back.");
    expect(text).toContain("Nothing is sent back before Dec 23, 2026.");
    expect(text.join(" ")).not.toMatch(/_/);
  });

  it("marks only the changes that loosen what agents must do", () => {
    const after = {
      ...preset,
      ask: { ...preset.ask, require: ["topic"], max_words: 150 },
      lint: { ...preset.lint, rules: { review_link_required: "enforce" } },
    };
    const rows = rulesDiff(preset, after);
    expect(rows.map(({ key, kind, loosens }) => [key, kind, loosens])).toEqual([
      ["require", "changed", true],
      ["max_words", "changed", false],
      ["level:possible_duplicate", "removed", true],
    ]);
    expect(rows[0].after).toBe("Every ask needs a topic.");
    expect(rulesDiff(preset, preset)).toEqual([]);
    const auto = rulesDiff(preset, {
      ...preset,
      rulings: { ...preset.rulings, auto_resolve: "tell" },
    });
    expect(auto).toMatchObject([{ key: "auto_resolve", loosens: true }]);
  });

  it("shows and flags changes to batching, waivers and matcher limits", () => {
    const before = {
      ask: { batching: { group_by: ["title_key", "topic"] } },
      lint: { mode: "warn", waivable: { possible_duplicate: false } },
      rulings: { max_active_matchers: 15 },
    };
    const after = {
      ask: { batching: { group_by: ["title_key", "subject"], level: "off" } },
      lint: { mode: "warn", waivable: { possible_duplicate: true } },
      rulings: { max_active_matchers: 25 },
    };
    expect(rulesDiff(before, after)).toMatchObject([
      {
        key: "batching_group_by",
        loosens: true,
        after: expect.stringContaining("same subject"),
      },
      {
        key: "batching_level",
        loosens: true,
        after: expect.stringContaining("no batch suggestions"),
      },
      {
        key: "waivable",
        loosens: true,
        after: expect.stringContaining("can waive"),
      },
      {
        key: "max_active_matchers",
        loosens: true,
        after: expect.stringContaining("25 rulings"),
      },
    ]);
    expect(
      rulesDiff(before, { ...before, lint: { mode: "warn" } }),
    ).toMatchObject([{ key: "waivable", kind: "removed", loosens: true }]);
    expect(
      rulesDiff({}, { ask: { batching: { level: "off" } } }),
    ).toMatchObject([{ key: "batching_level", loosens: true }]);
    expect(
      rulesDiff(after, before)
        .filter((row) => row.loosens)
        .map((row) => row.key),
    ).toEqual(["batching_group_by"]);
  });

  it("renders and compares compound Go durations", () => {
    const before = { ask: { default_after: "1h30m", max_by: "+90m" } };
    const after = { ask: { default_after: "1h30m5s", max_by: "1h29m30s" } };
    expect(rulesDiff(before, after)).toMatchObject([
      {
        key: "default_after",
        loosens: true,
        before: expect.stringContaining("1 hour and 30 minutes"),
      },
      {
        key: "max_by",
        loosens: false,
        after: expect.stringContaining("1 hour, 29 minutes and 30 seconds"),
      },
    ]);
    expect(
      rulesDiff({ ask: { max_by: ".3s" } }, { ask: { max_by: ".1s.2s" } }),
    ).toMatchObject([{ key: "max_by", loosens: false }]);
  });

  it("diffs the notes line by line", () => {
    const rows = notesDiff("a\nb\nc", "a\nB\nc\nd");
    expect(rows).toEqual([
      { type: "same", text: "a" },
      { type: "del", text: "b" },
      { type: "add", text: "B" },
      { type: "same", text: "c" },
      { type: "add", text: "d" },
    ]);
    expect(notesChanged(notesDiff("same", "same"))).toBe(false);
    expect(policyDay("2026-12-22")).toBe("Dec 22, 2026");
  });
});

describe("outbox senders", () => {
  const body = {
    base_version: 3,
    rules: preset,
    notes_md: "Lead with it.",
    change_note: "Shorter",
  };

  it("confirms an edit whose first send landed before its receipt was lost", async () => {
    const conflict = Object.assign(new Error("conflict"), { status: 409 });
    const landed = {
      version: 4,
      status: "active",
      base_version: 3,
      notes_md: "Lead with it.",
      change_note: "Shorter",
      rules: JSON.parse(stableJson(preset)),
    };
    const client = {
      putAskPolicy: vi.fn().mockRejectedValue(conflict),
      getAskPolicy: vi.fn().mockResolvedValue({ active: landed }),
    };
    expect(editLanded(landed, body)).toBe(true);
    await expect(
      sendAskPolicyMutation(client, {
        operation: POLICY_EDIT,
        request: { body },
      }),
    ).resolves.toBe(landed);
    // Someone else's version is a real conflict and keeps its status.
    client.getAskPolicy.mockResolvedValue({
      active: { ...landed, notes_md: "Theirs" },
    });
    await expect(
      sendAskPolicyMutation(client, {
        operation: POLICY_EDIT,
        request: { body },
      }),
    ).rejects.toMatchObject({ status: 409 });
    expect(client.putAskPolicy).toHaveBeenCalledWith(body);
  });

  it("requires a matching receipt for a decision and leaves other operations alone", async () => {
    const client = {
      confirmAskPolicy: vi.fn(async (version) => ({
        version,
        status: "active",
      })),
      rejectAskPolicy: vi.fn(async (version) => ({
        version,
        status: "active",
      })),
    };
    await expect(
      sendAskPolicyMutation(client, {
        operation: POLICY_CONFIRM,
        request: { version: 4, body: {} },
      }),
    ).resolves.toEqual({ version: 4, status: "active" });
    await expect(
      sendAskPolicyMutation(client, {
        operation: POLICY_REJECT,
        request: { version: 4, body: {} },
      }),
    ).rejects.toThrow("receipt");
    client.rejectAskPolicy.mockResolvedValueOnce({
      version: 4,
      status: "rejected",
    });
    await expect(
      sendAskPolicyMutation(client, {
        operation: POLICY_REJECT,
        request: { version: 4, body: {} },
      }),
    ).resolves.toEqual({ version: 4, status: "rejected" });
    expect(
      await sendAskPolicyMutation(client, { operation: "events.create" }),
    ).toBeUndefined();
  });
});
