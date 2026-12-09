import { describe, expect, it } from "vitest";

import { formatWait } from "../../src/lib/formatWait.js";

describe("formatWait", () => {
  it("formats a duration the way an operator reads it", () => {
    expect(formatWait(20_000)).toBe("<1m");
    expect(formatWait(41 * 60_000)).toBe("41m");
    expect(formatWait((3 * 60 + 12) * 60_000)).toBe("3h 12m");
    expect(formatWait(3 * 60 * 60_000)).toBe("3h");
    expect(formatWait((2 * 24 + 4) * 60 * 60_000)).toBe("2d 4h");
    expect(formatWait(Number.NaN)).toBe("");
  });
});
