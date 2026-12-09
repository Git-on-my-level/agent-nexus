import { describe, expect, it } from "vitest";

import { inboxSubjectNoun, splitTypedRef } from "../../src/lib/typedRef.js";

describe("splitTypedRef", () => {
  it("splits a typed ref and rejects a value that is not one", () => {
    expect(splitTypedRef("card:anx-7")).toEqual({
      prefix: "card",
      id: "anx-7",
    });
    expect(splitTypedRef(" thread:t-1 ")).toEqual({
      prefix: "thread",
      id: "t-1",
    });
    expect(splitTypedRef("no-separator")).toEqual({ prefix: "", id: "" });
    expect(splitTypedRef(":missing")).toEqual({ prefix: "", id: "" });
    expect(splitTypedRef("card:")).toEqual({ prefix: "", id: "" });
  });
});

describe("inboxSubjectNoun", () => {
  it("uses the operator noun, and returns an unknown prefix unchanged", () => {
    expect(inboxSubjectNoun("card")).toBe("Initiative");
    expect(inboxSubjectNoun("topic")).toBe("Project");
    expect(inboxSubjectNoun("mystery")).toBe("mystery");
    expect(inboxSubjectNoun("constructor")).toBe("constructor");
  });
});
