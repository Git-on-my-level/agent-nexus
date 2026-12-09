import { describe, expect, it } from "vitest";

import {
  humanLiveRefreshDelay,
  WORK_PAGE_LIMIT,
  WORK_ROW_CAP,
} from "../../src/lib/workPaging.js";

describe("work list paging", () => {
  it("keeps the contract page size and the list cap", () => {
    expect(WORK_PAGE_LIMIT).toBe(200);
    expect(WORK_ROW_CAP).toBe(2000);
  });

  it("runs a full human rescan at most once per 10 seconds", () => {
    expect(humanLiveRefreshDelay(10_000, 0)).toBe(0);
    expect(humanLiveRefreshDelay(12_000, 10_000)).toBe(8_000);
    expect(humanLiveRefreshDelay(20_000, 10_000)).toBe(0);
  });
});
