import { describe, expect, it } from "vitest";
import {
  BASE_CLEARANCE,
  FADE_MASK,
  JUMP_CHIP,
  PIN_SLOP,
  pinnedScrollTop,
  scrollPaddingFor,
  timelineClearance,
} from "../../src/lib/inboxComposerLayout.js";

describe("timeline clearance above the docked composer", () => {
  it("always clears the bottom fade, and the jump chip when it can show", () => {
    expect(timelineClearance()).toBe(BASE_CLEARANCE + FADE_MASK);
    expect(timelineClearance({ chip: true })).toBe(
      BASE_CLEARANCE + FADE_MASK + JUMP_CHIP,
    );
    expect(timelineClearance({ chip: true })).toBeGreaterThan(
      timelineClearance(),
    );
  });

  it("adds extra room and ignores nonsense", () => {
    expect(timelineClearance({ extra: 10 })).toBe(timelineClearance() + 10);
    expect(timelineClearance({ extra: -50 })).toBe(timelineClearance());
    expect(timelineClearance({ extra: Number.NaN })).toBe(timelineClearance());
  });

  it("scroll padding lands focused options above the clearance band", () => {
    expect(scrollPaddingFor({ chip: true })).toBeGreaterThan(
      timelineClearance({ chip: true }),
    );
  });
});

describe("pinnedScrollTop", () => {
  it("keeps a reader at the bottom when the dock grows", () => {
    // Was at the bottom of a 400px viewport; a notice shrinks it to 300px.
    const next = pinnedScrollTop(
      { scrollTop: 600, scrollHeight: 1000, clientHeight: 300 },
      400,
    );
    expect(next).toBe(700);
  });

  it("treats a reader within the slop as at the bottom", () => {
    const next = pinnedScrollTop(
      { scrollTop: 600 - PIN_SLOP + 1, scrollHeight: 1000, clientHeight: 300 },
      400,
    );
    expect(next).toBe(700);
  });

  it("leaves a reader who scrolled up where they are", () => {
    expect(
      pinnedScrollTop(
        { scrollTop: 100, scrollHeight: 1000, clientHeight: 300 },
        400,
      ),
    ).toBeNull();
  });

  it("does nothing when the height did not change or is unknown", () => {
    const box = { scrollTop: 600, scrollHeight: 1000, clientHeight: 400 };
    expect(pinnedScrollTop(box, 400)).toBeNull();
    expect(pinnedScrollTop(box, 0)).toBeNull();
    expect(pinnedScrollTop({}, 400)).toBeNull();
  });
});
