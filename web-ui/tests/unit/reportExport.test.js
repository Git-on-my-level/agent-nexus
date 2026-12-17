// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/svelte";
import { tick } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  buildStandaloneReportHtml,
  collectExportCss,
  ensureSvgViewBox,
  escapeHtml,
  exportSlug,
  markPrintPath,
  prepareReportExportClone,
  reportExportFilename,
  sanitizeExportCss,
  selectorForMatching,
  snapshotChartsForPrint,
} from "../../src/lib/reportExport.js";
import { reportExport } from "../../src/lib/reportExportState.svelte.js";
import ReportLayout from "../../src/lib/components/reports/ReportLayout.svelte";

vi.mock("$app/stores", async () => {
  const { writable } = await import("svelte/store");
  return { page: writable({ url: new URL("http://localhost/report") }) };
});
vi.mock("$app/navigation", () => ({ goto: vi.fn() }));

afterEach(() => {
  cleanup();
  reportExport.expanded = false;
  document.body.innerHTML = "";
  document.documentElement.className = "";
});

describe("escapeHtml", () => {
  it("escapes markup and quotes", () => {
    expect(escapeHtml(`<img src=x onerror="a('b')">&`)).toBe(
      "&lt;img src=x onerror=&quot;a(&#39;b&#39;)&quot;&gt;&amp;",
    );
    expect(escapeHtml(null)).toBe("");
  });
});

describe("reportExportFilename", () => {
  it("slugs the title and stamps the local date", () => {
    expect(
      reportExportFilename(
        "Omi Executive Pulse & Weekly — Q4",
        new Date(2026, 11, 7),
      ),
    ).toBe("omi-executive-pulse-weekly-q4-2026-12-07.html");
  });
  it("folds accents and falls back when nothing is left", () => {
    expect(exportSlug("Café Résumé")).toBe("cafe-resume");
    expect(reportExportFilename("💥 / ..", new Date(2026, 0, 2))).toBe(
      "report-2026-01-02.html",
    );
  });
  it("caps long titles without a trailing hyphen", () => {
    const slug = exportSlug(`${"a".repeat(79)} b`);
    expect(slug.length).toBeLessThanOrEqual(80);
    expect(slug.endsWith("-")).toBe(false);
  });
});

describe("CSS collection", () => {
  it("tests the element a pseudo-element hangs off", () => {
    expect(selectorForMatching(".a::before, summary::marker")).toBe(
      ".a, summary",
    );
    expect(selectorForMatching("::selection")).toBe("");
  });

  it("drops remote urls and cannot close the style element", () => {
    expect(
      sanitizeExportCss(
        `.a{background:url("https://x/y.png")} .b{background:url(data:image/png;base64,AA)} .c::after{content:"</style><script>"}`,
      ),
    ).toBe(
      `.a{background:none} .b{background:url(data:image/png;base64,AA)} .c::after{content:"<\\/style><script>"}`,
    );
  });

  it("keeps only rules the report uses, inside their at-rules", () => {
    const style = (selectorText, body = "color: red;") => ({
      selectorText,
      cssText: `${selectorText} { ${body} }`,
    });
    const sheets = [
      {
        cssRules: [
          { cssText: '@font-face { font-family: X; src: url("/x.woff2"); }' },
          { cssText: '@import url("/other.css");' },
          { cssText: "@keyframes spin { to { transform: rotate(1turn); } }" },
          style(".used"),
          style(".unused"),
          style(".used::after"),
          style("bad[selector"),
          {
            cssText:
              "@media (max-width: 600px) { .used { color: blue; } .unused { color: blue; } }",
            cssRules: [style(".used", "color: blue;"), style(".unused")],
          },
          {
            cssText: "@media print { .unused { color: blue; } }",
            cssRules: [style(".unused")],
          },
          { cssText: "@property --tw-x { syntax: '*'; inherits: false; }" },
        ],
      },
      {
        get cssRules() {
          throw new Error("cross-origin");
        },
      },
    ];
    const matches = (selector) => {
      if (selector === "bad[selector") throw new SyntaxError("bad");
      return selector === ".used";
    };
    const css = collectExportCss(sheets, matches);
    expect(css).not.toContain("@font-face");
    expect(css).not.toContain("@import");
    expect(css).not.toContain("@keyframes");
    expect(css).not.toContain(".unused");
    expect(css).not.toContain("@media print");
    expect(css).toContain(".used { color: red; }");
    expect(css).toContain(".used::after { color: red; }");
    expect(css).toContain(
      "@media (max-width: 600px) {\n.used { color: blue; }\n}",
    );
    expect(css).toContain("@property --tw-x");
  });
});

describe("buildStandaloneReportHtml", () => {
  it("is a single file with no way to reach the network", () => {
    const html = buildStandaloneReportHtml({
      title: `Pulse <script>alert(1)</script>`,
      summary: `Weekly & "exec"`,
      meta: ["Version 3", "", "<b>x</b>"],
      sourceUrl: "https://anx.example/o/acme/w/main/docs/pulse",
      exportedAt: "2026-12-17 09:00",
      css: ".a { color: red; }",
      bodyHtml: '<section class="visual-report">Body</section>',
    });
    expect(html.startsWith("<!DOCTYPE html>")).toBe(true);
    expect(html).toContain(
      `<meta http-equiv="Content-Security-Policy" content="default-src 'none';`,
    );
    expect(html).toContain(
      "<title>Pulse &lt;script&gt;alert(1)&lt;/script&gt;</title>",
    );
    expect(html).not.toContain("<script>");
    expect(html).toContain("Weekly &amp; &quot;exec&quot;");
    expect(html).toContain("Version 3 · &lt;b&gt;x&lt;/b&gt; · <a href=");
    expect(html).toContain('<section class="visual-report">Body</section>');
    expect(html).toContain("@media print");
    expect(html).not.toMatch(/<link\b/);
    expect(html).not.toMatch(/\bsrc=["']https?:/);
  });

  it("refuses a non-web source link", () => {
    const html = buildStandaloneReportHtml({
      title: "R",
      sourceUrl: "javascript:alert(1)",
      bodyHtml: "",
    });
    expect(html).not.toContain("javascript:");
    expect(html).not.toContain("Open in Agent Nexus");
  });
});

describe("prepareReportExportClone", () => {
  function reportFixture() {
    const root = document.createElement("section");
    root.className = "visual-report";
    root.innerHTML = `
      <div class="report-toolbar" data-export-omit><select><option>x</option></select></div>
      <button type="button" class="report-project" aria-pressed="true" onclick="alert(1)"><strong>Shipped</strong></button>
      <a href="/o/acme/w/main/docs/x" onmouseover="alert(1)">Doc</a>
      <a href="javascript:alert(1)">Bad</a>
      <a href="#local">Local</a>
      <img src="https://tracker.example/p.gif" alt="pixel">
      <div tabindex="0">Scroll</div>
      <figure data-report-chart data-chart-state="ready">
        <div class="chart-surface" _echarts_instance_="ec_1" style="height: 300px">
          <div style="position: relative; width: 640px; height: 300px">
            <svg width="640" height="300" style="position:absolute"><rect width="10" height="10"></rect></svg>
          </div>
          <div class="tooltip-host"><div class="report-tooltip">tip</div></div>
        </div>
        <p class="chart-notice">Preparing chart.</p>
        <details class="chart-data"><summary>View chart data</summary><table><tr><td>1</td></tr></table></details>
      </figure>
      <figure data-report-chart data-chart-state="pending">
        <div class="chart-surface"></div>
        <p class="chart-notice">Preparing chart.</p>
        <details class="chart-data"><summary>View chart data</summary><table><tr><td>2</td></tr></table></details>
      </figure>
      <script>alert(1)</script>`;
    return root;
  }

  it("leaves static, script-free markup", () => {
    const root = prepareReportExportClone(reportFixture(), {
      baseUrl: "https://anx.example/o/acme/w/main/docs/pulse",
    });
    const html = root.outerHTML;
    expect(root.querySelector(".report-toolbar")).toBeNull();
    expect(root.querySelector("script, select, button")).toBeNull();
    expect(html).not.toMatch(/\son\w+=/i);
    expect(html).not.toContain("javascript:");
    expect(html).not.toContain("tracker.example");
    expect(html).not.toContain("tabindex");
    expect(html).toContain("pixel");

    const project = root.querySelector("span.report-project");
    expect(project?.textContent).toBe("Shipped");
    expect(project?.hasAttribute("aria-pressed")).toBe(false);

    const doc = [...root.querySelectorAll("a")].find(
      (a) => a.textContent === "Doc",
    );
    expect(doc?.getAttribute("href")).toBe(
      "https://anx.example/o/acme/w/main/docs/x",
    );
    expect(doc?.getAttribute("rel")).toBe("noopener noreferrer");
    expect(
      [...root.querySelectorAll("a")]
        .find((a) => a.textContent === "Local")
        ?.getAttribute("href"),
    ).toBe("#local");
  });

  it("keeps each drawn chart as a scalable SVG", () => {
    const root = prepareReportExportClone(reportFixture(), {
      baseUrl: "https://anx.example/",
    });
    const [drawn, pending] = root.querySelectorAll("[data-report-chart]");
    const surface = drawn.querySelector(".chart-surface");
    const svg = surface.querySelector("svg");
    expect(surface.children).toHaveLength(1);
    expect(surface.firstElementChild).toBe(svg);
    expect(surface.hasAttribute("_echarts_instance_")).toBe(false);
    expect(svg.getAttribute("viewBox")).toBe("0 0 640 300");
    expect(svg.hasAttribute("width")).toBe(false);
    expect(svg.getAttribute("style")).toContain("width:100%");
    expect(drawn.querySelector(".chart-notice")).toBeNull();
    expect(drawn.querySelector("details.chart-data").open).toBe(false);
    expect(root.querySelector(".report-tooltip")).toBeNull();

    // A chart that never drew falls back to its values, open.
    expect(pending.querySelector(".chart-surface")).toBeNull();
    expect(pending.querySelector("details.chart-data").open).toBe(true);
    expect(pending.querySelector(".chart-notice").textContent).toBe(
      "Chart values are listed in the table below.",
    );
  });

  it("does not overwrite an existing viewBox", () => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 10 10");
    svg.setAttribute("width", "640");
    svg.setAttribute("height", "300");
    ensureSvgViewBox(svg);
    expect(svg.getAttribute("viewBox")).toBe("0 0 10 10");
  });
});

describe("snapshotChartsForPrint", () => {
  it("freezes each drawn chart into a vector image and removes it after", () => {
    document.body.innerHTML = `
      <figure data-report-chart>
        <div class="chart-surface" aria-label="Revenue chart">
          <div><svg xmlns="http://www.w3.org/2000/svg" width="640" height="300"><rect width="10" height="10"></rect></svg></div>
        </div>
      </figure>
      <figure data-report-chart><div class="chart-surface"></div></figure>`;
    const undo = snapshotChartsForPrint(document.body);
    const images = document.querySelectorAll("img.chart-print-snapshot");
    expect(images).toHaveLength(1);
    const src = images[0].getAttribute("src");
    expect(src.startsWith("data:image/svg+xml;charset=utf-8,")).toBe(true);
    expect(decodeURIComponent(src)).toContain('viewBox="0 0 640 300"');
    expect(images[0].alt).toBe("Revenue chart");
    expect(
      document.querySelectorAll(".chart-surface.anx-print-snapshotted"),
    ).toHaveLength(1);
    // The live chart is untouched.
    expect(document.querySelector("svg").hasAttribute("viewBox")).toBe(false);

    undo();
    expect(document.querySelectorAll(".chart-print-snapshot")).toHaveLength(0);
    expect(document.querySelectorAll(".anx-print-snapshotted")).toHaveLength(0);
  });
});

describe("markPrintPath", () => {
  it("hides everything off the path to the printed element and undoes it", () => {
    document.body.innerHTML = `
      <nav id="sidebar"></nav>
      <div id="shell" class="layout">
        <header id="topbar"></header>
        <main id="main"><div id="doc"></div><aside id="rail"></aside></main>
      </div>
      <div id="toast"></div>`;
    const root = document.getElementById("doc");
    const undo = markPrintPath(root);
    const has = (id, cls) =>
      document.getElementById(id).classList.contains(cls);
    expect(
      document.documentElement.classList.contains("anx-print-report"),
    ).toBe(true);
    expect(has("doc", "anx-print-root")).toBe(true);
    expect(has("main", "anx-print-path")).toBe(true);
    expect(has("shell", "anx-print-path")).toBe(true);
    for (const id of ["sidebar", "topbar", "rail", "toast"])
      expect(has(id, "anx-print-hide")).toBe(true);
    expect(document.body.classList.contains("anx-print-path")).toBe(false);

    undo();
    expect(document.querySelectorAll("[class*='anx-print']")).toHaveLength(0);
    expect(document.getElementById("shell").className).toBe("layout");
    expect(
      document.documentElement.classList.contains("anx-print-report"),
    ).toBe(false);
  });
});

describe("ReportLayout in export", () => {
  const now = Date.parse("2026-10-03T07:00:00Z");
  const panel = (id) => ({
    id,
    project_id: "release",
    type: "explanation",
    title: `${id} panel`,
    author: "Report author",
    provenance: "reported",
    observed_at: "2026-10-03T07:00:00Z",
    freshness: "current",
    source_ids: [],
    data: { text: `${id} body` },
  });
  const ref = (panel_id) => ({ type: "panel", panel_id });
  const panels = [panel("overview"), panel("detail"), panel("hidden")];
  const node = {
    type: "stack",
    children: [
      {
        type: "tabs",
        id: "views",
        items: [
          { id: "all", label: "Overview", children: [ref("overview")] },
          { id: "detail", label: "Details", children: [ref("detail")] },
        ],
      },
      {
        type: "disclosure",
        id: "more",
        title: "More evidence",
        children: [ref("hidden")],
      },
    ],
  };
  const props = {
    node,
    panelsById: new Map(panels.map((item) => [item.id, item])),
    sources: [],
    now,
    tabSelections: new Map(),
    oninspect: vi.fn(),
    ontab: vi.fn(),
  };

  it("shows one tab and a closed disclosure on screen", () => {
    render(ReportLayout, props);
    expect(screen.getByRole("tablist")).toBeTruthy();
    expect(screen.queryByText("overview body")).not.toBeNull();
    expect(screen.queryByText("detail body")).toBeNull();
    expect(screen.queryByText("hidden body")).toBeNull();
  });

  it("expands every tab under its heading and opens disclosures", async () => {
    const { container } = render(ReportLayout, props);
    reportExport.expanded = true;
    await tick();
    expect(screen.queryByRole("tablist")).toBeNull();
    const headings = [
      ...container.querySelectorAll(".report-tab-expanded-heading"),
    ].map((h) => h.textContent.trim());
    expect(headings).toEqual(["Overview", "Details"]);
    expect(screen.queryByText("overview body")).not.toBeNull();
    expect(screen.queryByText("detail body")).not.toBeNull();
    expect(screen.queryByText("hidden body")).not.toBeNull();
    expect(container.querySelector("details").open).toBe(true);
    container.querySelector("details").dispatchEvent(new Event("toggle"));

    reportExport.expanded = false;
    await tick();
    expect(screen.getByRole("tablist")).toBeTruthy();
    expect(screen.queryByText("detail body")).toBeNull();
    expect(container.querySelector("details").open).toBe(false);
  });

  it("opens fallback chart data table during print snapshot when SVG is missing and restores state", () => {
    const root = document.createElement("div");
    root.innerHTML = `
      <figure data-report-chart>
        <div class="chart-surface"></div>
        <p class="chart-notice">Preparing chart</p>
        <details class="chart-data"><summary>Data table</summary><table><tr><td>42</td></tr></table></details>
      </figure>
    `;
    const figure = root.querySelector("[data-report-chart]");
    const details = root.querySelector("details.chart-data");
    const restore = snapshotChartsForPrint(root);
    expect(figure.classList.contains("anx-print-chart-fallback")).toBe(true);
    expect(details.hasAttribute("open")).toBe(true);
    restore();
    expect(figure.classList.contains("anx-print-chart-fallback")).toBe(false);
    expect(details.hasAttribute("open")).toBe(false);
  });
});
