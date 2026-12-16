import { describe, expect, it } from "vitest";

import { HEADLINE_MAX, headline, plainTitle } from "../../src/lib/headline.js";

const RULING =
  "Physics Frontier targets, 3-Patch Stop Rule and Delete-First / Measurable-Slice Counterweight. (1) Primary targets across Omi are anchored to the Physics Frontier (prior charter goals kept beside them as Near-term reference): unit cost $0.015-$0.025/audio-h.";

describe("headline", () => {
  it("keeps a title that already fits, whitespace squashed", () => {
    expect(headline("  Ship   v2 \n now ")).toEqual({
      text: "Ship v2 now",
      full: "Ship v2 now",
      cut: false,
    });
  });

  it("ends a paragraph-long subject at its first sentence", () => {
    const h = headline(RULING);
    expect(h.text).toBe(
      "Physics Frontier targets, 3-Patch Stop Rule and Delete-First / Measurable-Slice Counterweight",
    );
    expect(h.cut).toBe(true);
    expect(h.full).toBe(RULING);
  });

  it("keeps a question mark, drops a colon", () => {
    const tail = " more words".repeat(20);
    expect(headline(`Should we retire the old ingest path?${tail}`).text).toBe(
      "Should we retire the old ingest path?",
    );
    expect(
      headline(`Decision needed on the billing cutover: ${tail}`).text,
    ).toBe("Decision needed on the billing cutover");
  });

  it("skips a stub break and cuts at a whole word", () => {
    const h = headline(`Note: ${"alpha beta gamma ".repeat(12)}`);
    expect(h.text.endsWith("…")).toBe(true);
    expect(h.text.length).toBeLessThanOrEqual(HEADLINE_MAX + 1);
    expect(h.text).not.toMatch(/\s…$/);
    expect(h.full.startsWith(h.text.slice(0, -1))).toBe(true);
  });

  it("hard-cuts an unbroken token", () => {
    const h = headline("x".repeat(300));
    expect(h.text).toBe(`${"x".repeat(HEADLINE_MAX)}…`);
  });

  it("treats missing values as empty", () => {
    expect(headline(undefined)).toEqual({ text: "", full: "", cut: false });
  });
});

describe("headline link syntax", () => {
  it("shows a mention link as @Label", () => {
    expect(
      headline("Ask [@Omi Control Release](mention://agent/00b186ff) to ship")
        .text,
    ).toBe("Ask @Omi Control Release to ship");
    expect(headline("Ping [Ada](mention://agent/1)").text).toBe("Ping @Ada");
  });

  it("drops a mention link cut mid-URL by a stored subject", () => {
    expect(
      headline(
        "Status for [@Omi Control Release](mention://agent/00b186ff-42a6-4ec7-b2",
      ).text,
    ).toBe("Status for @Omi Control Release");
  });

  it("shows an ordinary link as its label and drops bare mention URLs", () => {
    expect(headline("See [the PR](https://example.com/pr/1) now").text).toBe(
      "See the PR now",
    );
    expect(plainTitle("Hand off to mention://agent/42 today")).toBe(
      "Hand off to  today",
    );
  });

  it("cuts a long title at a word boundary, never mid-word", () => {
    const words = Array.from({ length: 40 }, (_, i) => `word${i}`).join(" ");
    const h = headline(`[@Release](mention://agent/1) ${words}`);
    expect(h.cut).toBe(true);
    expect(h.text.endsWith("…")).toBe(true);
    expect(h.text).not.toContain("mention://");
    expect(h.text.slice(0, -1)).toMatch(/word\d+$/);
  });
});
