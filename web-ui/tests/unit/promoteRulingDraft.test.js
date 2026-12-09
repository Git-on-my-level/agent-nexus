// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from "vitest";
import {
  applyRestoredPromoteDraft,
  nextPromoteKey,
  promoteBodyKey,
  promoteDraftTarget,
  promoteSnapshot,
} from "../../src/lib/promoteRulingDraft.js";

describe("promoteRulingDraft", () => {
  const base = {
    askRef: "event:ask-1",
    question: "Merge?",
    answer: "Yes",
    kind: "answer",
  };

  beforeEach(() => {
    localStorage.clear();
  });

  it("builds stable target keys per ask", () => {
    expect(promoteDraftTarget("event:ask-1")).toBe(
      "ruling:promote:event:ask-1",
    );
    expect(promoteDraftTarget("")).toBe("");
  });

  it("reuses the pending idempotency key for identical retries and rotates on edit", () => {
    const first = nextPromoteKey(base, "", "");
    expect(first.key).toMatch(/^promote-/);
    expect(first.bodyKey).toBe(promoteBodyKey(base));

    const retry = nextPromoteKey(base, first.key, first.bodyKey);
    expect(retry.key).toBe(first.key);

    const edited = { ...base, answer: "Yes, after tests" };
    const next = nextPromoteKey(edited, first.key, first.bodyKey);
    expect(next.key).not.toBe(first.key);
    expect(next.bodyKey).toBe(promoteBodyKey(edited));
  });

  it("restores saved edits and preserves the idempotency key only while the body matches", () => {
    const edited = { ...base, answer: "Edited answer" };
    const snap = promoteSnapshot(edited, {
      idempotencyKey: "promote-saved-1",
      bodyKey: promoteBodyKey(edited),
    });
    const restored = applyRestoredPromoteDraft(base, snap);
    expect(restored.draft.answer).toBe("Edited answer");
    expect(restored.idempotencyKey).toBe("promote-saved-1");
    expect(restored.bodyKey).toBe(promoteBodyKey(edited));

    const tampered = applyRestoredPromoteDraft(base, {
      ...snap,
      answer: "Changed elsewhere",
    });
    expect(tampered.draft.answer).toBe("Changed elsewhere");
    expect(tampered.idempotencyKey).toBe("");
    expect(tampered.bodyKey).toBe("");
  });
});
