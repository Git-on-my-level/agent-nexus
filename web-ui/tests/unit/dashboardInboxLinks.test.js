// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { tick } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { askVisualPanels, dashboardLinks } from "$lib/askVisuals.js";
import DeskInboxShell from "$lib/components/inbox/DeskInboxShell.svelte";
import DataPanel from "$lib/components/reports/DataPanel.svelte";
import SnapshotReport from "$lib/components/reports/SnapshotReport.svelte";
import { isInboxThreadPath, safeInternalPath } from "$lib/internalLinks.js";
import { renderMarkdown } from "$lib/markdown.js";
import { validateSnapshotReport } from "$lib/visualReports.js";
import { detailOf, fakeCore, thread } from "./inboxStoreFixtures.js";

afterEach(() => {
  cleanup();
  localStorage.clear();
  history.replaceState(null, "", "/");
});

const panel = (type, data, props = {}) => ({
  id: type,
  project_id: "p",
  type,
  title: type,
  author: "a",
  provenance: "reported",
  observed_at: null,
  freshness: "unknown",
  source_ids: [],
  data,
  ...props,
});
const report = (panels, props = {}) => ({
  kind: "anx.visual-report",
  schema_version: 1,
  title: "T",
  summary: "S",
  generated_at: "2026-10-01T00:00:00Z",
  projects: [{ id: "p", title: "P", summary: "P", outcome: "P" }],
  sources: [],
  panels,
  ...props,
});
const linkTable = (...links) =>
  panel("table", {
    columns: ["Go to"],
    rows: links.map((link) => ({
      cells: [{ link, label: "Open" }],
      source_ids: [],
    })),
  });
const entityTable = (id, entity) =>
  panel(
    "table",
    { columns: ["Name"], rows: [{ cells: [entity], source_ids: [], entity }] },
    { id },
  );

describe("internal links", () => {
  const corpus = JSON.parse(
    readFileSync("../contracts/fixtures/visual-reports/internal-links.json"),
  );
  it("matches the shared corpus, alone and in a link cell", () => {
    for (const { path, valid } of corpus) {
      expect(safeInternalPath(path), path).toBe(valid ? path : "");
      const result = validateSnapshotReport(report([linkTable(path)]));
      expect(result.valid, path).toBe(valid);
    }
  });

  it("recognises links to one inbox thread", () => {
    for (const [path, expected] of [
      ["/hosted/inbox?open=w/t", true],
      ["/hosted/inbox?tab=done&open=w%2Ft#x", true],
      ["/hosted/o/acme/inbox/t", true],
      ["/hosted/o/acme/w/main/inbox/t?x=1", true],
      ["/hosted/inbox", false],
      ["/hosted/inbox?open=", false],
      ["/hosted/inbox#?open=w/t", false],
      ["/hosted/o/acme/inbox/", false],
      ["/hosted/o/acme/dashboards?next=/inbox/t", false],
      ["/hosted/dashboards/w/s?open=w/t", false],
    ])
      expect(isInboxThreadPath(path), path).toBe(expected);
  });

  it("opens internal table links in the same tab and marks them", () => {
    const { container } = render(DataPanel, {
      panel: linkTable(
        "/hosted/inbox?open=w/t",
        "/hosted/dashboards/w/s",
        "https://example.com/a",
        "/admin",
      ),
    });
    const attrs = [...container.querySelectorAll("a.cell-link")].map((a) => [
      a.getAttribute("href"),
      a.target,
      a.dataset.anxInternalLink,
      a.dataset.anxInboxLink,
    ]);
    expect(attrs).toEqual([
      ["/hosted/inbox?open=w/t", "", "true", "true"],
      ["/hosted/dashboards/w/s", "", "true", undefined],
      ["https://example.com/a", "_blank", undefined, undefined],
    ]);
  });

  it("renders internal links in callout markdown", () => {
    const { container } = render(DataPanel, {
      panel: panel("callout", {
        tone: "info",
        text: "[Decide](/hosted/inbox?a=1&open=w/t) or [read](https://example.com)",
      }),
    });
    const [inbox, external] = container.querySelectorAll("a");
    expect(inbox.getAttribute("href")).toBe("/hosted/inbox?a=1&open=w/t");
    expect(inbox.hasAttribute("target")).toBe(false);
    expect(inbox.dataset).toMatchObject({
      anxInternalLink: "true",
      anxInboxLink: "true",
    });
    expect(external.target).toBe("_blank");
    expect(external.rel).toBe("noopener noreferrer");
    const forged = renderMarkdown(
      `<a href="https://example.com" data-anx-internal-link="true">x</a> <a href="/hosted/inbox" target="_blank">y</a>`,
    );
    expect(forged.match(/data-anx-internal-link/g)).toHaveLength(1);
    expect(forged.match(/_blank/g)).toHaveLength(1);
  });
});

describe("ask dashboards and visuals", () => {
  it("builds dashboard destinations and drops unsafe ones", () => {
    const entry = {
      dashboard_links: [
        { slug: "ops" },
        { workspace: "b", slug: "co", label: "Co", entity: "a b", panel_id: "k:1" },
        { slug: "../x" },
        null,
      ],
    };
    const hrefs = (options) =>
      dashboardLinks(entry, options).map((l) => l.attributes?.href);
    expect(hrefs({ workspace: "w" })).toEqual([
      "/hosted/dashboards/w/ops",
      "/hosted/dashboards/b/co?entity=a+b#k%3A1",
    ]);
    const resolve = vi.fn(({ slug }) =>
      slug === "ops" ? "javascript:alert(1)" : "/?dashboard=co",
    );
    expect(hrefs({ workspace: "w", resolve })).toEqual([
      undefined,
      "/?dashboard=co",
    ]);
    expect(resolve.mock.calls[0][0]).toMatchObject({ workspace: "w", slug: "ops" });
    expect(dashboardLinks({})).toEqual([]);
  });

  it("fills panel defaults and hides panels it cannot validate", () => {
    const note = {
      type: "callout",
      title: "Note",
      data: { tone: "info", text: "Hi" },
    };
    const { panels, hidden } = askVisualPanels([
      note,
      { ...note, type: "script" },
      { ...note, author: "ops" },
      null,
      note,
    ]);
    expect(panels.map(({ panel }) => panel.id)).toEqual(["visual-1", "visual-3"]);
    expect(panels[0].quietMeta).toContain("agent");
    expect(panels[1].quietMeta).toBe("");
    expect(hidden).toBe(3);
  });

  it("shows chips and entity-linked panels inside the proposal", async () => {
    const { client } = fakeCore([thread("1")]);
    client.get.mockResolvedValue(
      detailOf(thread("1"), [
        {
          kind: "proposal",
          id: "p",
          title: "Ship?",
          dashboard_links: [{ workspace: "w", slug: "ops", label: "Operations" }],
          visuals: [
            {
              type: "metric-strip",
              title: "KPIs",
              data: {
                items: [
                  { label: "MRR", value: "$1", detail: "", entity: "mrr" },
                  { label: "Churn", value: "2%", detail: "", entity: "churn" },
                ],
              },
            },
            { type: "table", title: "Rows", data: entityTable("t", "mrr").data },
          ],
        },
      ]),
    );
    const view = render(DeskInboxShell, {
      host: { client, principalKey: "reader" },
    });
    const chip = (await view.findByText("Operations")).closest("a");
    expect(chip.getAttribute("href")).toBe("/hosted/dashboards/w/ops");
    expect(chip.querySelector("[data-icon=dashboard]")).toBeTruthy();
    const visuals = view.container.querySelector(
      "[data-component=DecisionBlock] [data-ask-visuals]",
    );
    expect(visuals.querySelectorAll("[data-report-panel]")).toHaveLength(2);
    expect(visuals.textContent).not.toContain("Age unknown");
    await fireEvent.click(visuals.querySelector(".metric[data-entity=mrr]"));
    expect(visuals.querySelector("tr.entity-pinned")).toBeTruthy();
  });
});

describe("dashboard deep links", () => {
  const pinned = (container) =>
    container.querySelector(".report-pinned-label strong")?.textContent;

  it("pins the prop, then the URL, and follows a new report", async () => {
    history.replaceState(null, "", "/?entity=url");
    const first = report([entityTable("a", "churn")]);
    const view = render(SnapshotReport, { report: first, pinEntity: "churn" });
    await tick();
    expect(pinned(view.container)).toBe("churn");
    expect(view.container.querySelector("tr.entity-pinned")).toBeTruthy();
    await fireEvent.click(view.container.querySelector(".report-pinned-clear"));
    expect(pinned(view.container)).toBeUndefined();
    await view.rerender({
      report: report([entityTable("a", "next")]),
      pinEntity: "next",
    });
    expect(pinned(view.container)).toBe("next");
    cleanup();

    const fromUrl = render(SnapshotReport, { report: first });
    await tick();
    expect(pinned(fromUrl.container)).toBe("url");
    cleanup();
    const disabled = render(SnapshotReport, { report: first, pinEntity: "" });
    await tick();
    expect(pinned(disabled.container)).toBeUndefined();
  });

  it("brings a linked panel out of its tab and fold", async () => {
    history.replaceState(null, "", "/#b");
    const scrolled = vi.fn();
    Element.prototype.scrollIntoView = scrolled;
    try {
      const child = (id) => ({ type: "panel", panel_id: id });
      const { container } = render(SnapshotReport, {
        report: report([entityTable("a", "x"), entityTable("b", "y")], {
          layout: {
            type: "tabs",
            id: "t",
            items: [
              { id: "one", label: "One", children: [child("a")] },
              {
                id: "two",
                label: "Two",
                children: [
                  { type: "fold", label: "F", children: [child("b")] },
                ],
              },
            ],
          },
        }),
      });
      await waitFor(() => expect(scrolled).toHaveBeenCalled());
      expect(scrolled.mock.contexts.at(-1).dataset.reportPanel).toBe("b");
      expect(container.querySelector("details").open).toBe(true);
    } finally {
      delete Element.prototype.scrollIntoView;
    }
  });
});
