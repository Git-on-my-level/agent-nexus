import { describe, expect, it } from "vitest";

import { mergeDashboardReports } from "../../src/lib/dashboardReports.js";
import { visualReportExample } from "../fixtures/visualReportExample.js";

describe("mergeDashboardReports", () => {
  it("keeps a pin and accumulates reports across pages", () => {
    const first = {
      status: "ok",
      pinned_ref: "document:first",
      reports: [{ id: "first", report: visualReportExample }],
      next_cursor: "two",
      has_more: true,
    };
    const merged = mergeDashboardReports(first, {
      status: "ok",
      pinned_ref: null,
      reports: [
        { id: "first", report: visualReportExample },
        { id: "second", report: visualReportExample },
      ],
      has_more: false,
    });
    expect(merged.reports.map((report) => report.id)).toEqual([
      "first",
      "second",
    ]);
    expect(merged.pinned_ref).toBe("document:first");
    expect(merged.has_more).toBe(false);
  });
});
