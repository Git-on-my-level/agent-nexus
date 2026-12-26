import { describe, expect, it } from "vitest";
import {
  INBOX_RESPONSE_OUTCOMES,
  isInboxResponseOutcome,
} from "../../src/lib/askDelivery.js";

describe("response outcomes", () => {
  it("accepts every outcome the generated contract enum carries", () => {
    expect(INBOX_RESPONSE_OUTCOMES).toContain("needs_context");
    expect(INBOX_RESPONSE_OUTCOMES).toContain("resolved");
    for (const outcome of INBOX_RESPONSE_OUTCOMES) {
      expect(isInboxResponseOutcome(outcome)).toBe(true);
    }
    expect(isInboxResponseOutcome("nonsense")).toBe(false);
    expect(isInboxResponseOutcome(undefined)).toBe(false);
  });
});
