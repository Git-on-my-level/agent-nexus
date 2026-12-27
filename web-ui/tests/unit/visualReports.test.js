import { describe, expect, it } from "vitest";

import {
  validateSnapshotReport,
} from "../../src/lib/visualReports.js";
import {
  VISUAL_REPORT_EXAMPLE_OBSERVED_AT,
  visualReportExample,
  visualReportExampleContent,
} from "../fixtures/visualReportExample.js";
const copy = () => JSON.parse(visualReportExampleContent);
const panelOf = (report, type) =>
  report.panels.find((panel) => panel.type === type);
describe("snapshot reports", () => {
  it("checks named views, exclusive bindings and static fallback data", () => {
    const report = copy();
    const panel = panelOf(report, "evidence-table");
    report.panels = [panel];
    const valid = () => validateSnapshotReport(report).valid;
    panel.fallback = { as_of: report.generated_at, data: panel.data };
    panel.data = {};
    expect(valid()).toBe(true);
    const ctx = { circle: "team/dev-1", view: "open_items" };
    panel.source = { ctx };
    expect(validateSnapshotReport(JSON.stringify(report)).valid).toBe(true);
    panel.fallback.data = {};
    expect(valid()).toBe(false);
    delete panel.fallback;
    expect(valid()).toBe(true);
    for (const source of [
      { series: "events", ctx },
      { ctx: null },
      { ctx: { ...ctx, sql: "x" } },
      ...["", "SELECT", "a.b", "v;", "v()", "'v'", "x y", "a".repeat(64)].map(
        (view) => ({ ctx: { ...ctx, view } }),
      ),
      ...["", "/x", "a/", "a/../b", "A", "a".repeat(128)].map((circle) => ({
        ctx: { ...ctx, circle },
      })),
    ]) {
      panel.source = source;
      expect(valid()).toBe(false);
    }
    panel.source = { series: "events" };
    expect(valid()).toBe(false);
  });
  it("excludes v1 previews and live queries", () => {
    const report = copy();
    report.panels = [panelOf(report, "artifact-preview")];
    expect(validateSnapshotReport(report).valid).toBe(false);
    Object.assign(report.panels[0], {
      type: "live-collection",
      data: { collection: "loops" },
    });
    expect(validateSnapshotReport(report).valid).toBe(false);
  });
});
