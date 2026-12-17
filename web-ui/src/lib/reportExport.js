/**
 * Export helpers for visual reports: a print-ready page and a standalone,
 * single-file HTML document.
 *
 * Everything here is plain DOM and string work with no Svelte and no
 * network, so it can be tested on its own. The browser orchestration (expand
 * every tab, wait for charts, print or download) lives in
 * `reportExportSession.js`.
 */

/** Marks an element the export leaves out (filters, edit and inspect controls). */
export const EXPORT_OMIT_ATTRIBUTE = "data-export-omit";

const HTML_ESCAPES = {
  "&": "&amp;",
  "<": "&lt;",
  ">": "&gt;",
  '"': "&quot;",
  "'": "&#39;",
};

/** Escape text for an HTML text node or a quoted attribute value. */
export function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => HTML_ESCAPES[ch]);
}

/** `YYYY-MM-DD` in the reader's own calendar, which is the day they exported. */
export function exportDateStamp(date = new Date()) {
  const pad = (n) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** A filesystem-safe slug: lower case ASCII words joined by hyphens. */
export function exportSlug(title, fallback = "report") {
  const slug = String(title ?? "")
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 80)
    .replace(/-+$/g, "");
  return slug || fallback;
}

/** `<slug>-YYYY-MM-DD.html`. */
export function reportExportFilename(title, date = new Date()) {
  return `${exportSlug(title)}-${exportDateStamp(date)}.html`;
}

/**
 * Pseudo-elements never match an element, so `querySelector` cannot test a
 * rule that styles one. Testing the element it hangs off keeps `::marker`,
 * `::before` and friends whenever their element is in the report.
 */
const PSEUDO_ELEMENT =
  /::?(?:before|after|marker|placeholder|selection|backdrop|first-line|first-letter|file-selector-button|-webkit-[\w-]+|-moz-[\w-]+)(?:\([^)]*\))?/gi;

export function selectorForMatching(selectorText) {
  return String(selectorText ?? "")
    .split(",")
    .map((part) => part.replace(PSEUDO_ELEMENT, "").trim())
    .filter(Boolean)
    .join(", ");
}

/**
 * At-rules the standalone file must not carry: fonts and imports would be
 * fetched from the app's origin (which a file opened offline cannot reach),
 * and animations only matter to a live page.
 */
const DROPPED_AT_RULES = new Set([
  "font-face",
  "import",
  "charset",
  "namespace",
  "keyframes",
  "-webkit-keyframes",
  "page",
]);

/** Remove references to anything outside the file and keep `</style>` out. */
export function sanitizeExportCss(cssText) {
  return String(cssText ?? "")
    .replace(/url\(\s*(['"]?)(.*?)\1\s*\)/gi, (match, _quote, target) =>
      /^data:/i.test(String(target).trim()) ? match : "none",
    )
    .replace(/<\/(style)/gi, "<\\/$1");
}

function collectRules(rules, matches, out) {
  for (const rule of Array.from(rules ?? [])) {
    const text = String(rule?.cssText ?? "");
    if (!text) continue;
    const atName = /^\s*@([\w-]+)/.exec(text)?.[1]?.toLowerCase() ?? "";
    if (atName && DROPPED_AT_RULES.has(atName)) continue;
    if (typeof rule.selectorText === "string") {
      const selector = selectorForMatching(rule.selectorText);
      let keep = false;
      try {
        keep = Boolean(selector) && matches(selector);
      } catch {
        keep = false;
      }
      if (keep) out.push(text);
      continue;
    }
    if (atName && rule.cssRules) {
      // A grouping rule (@media, @supports, @container, @layer): keep the
      // prelude and only the inner rules the report uses.
      const inner = [];
      collectRules(rule.cssRules, matches, inner);
      const brace = text.indexOf("{");
      if (inner.length && brace > 0)
        out.push(`${text.slice(0, brace).trim()} {\n${inner.join("\n")}\n}`);
      continue;
    }
    // Declarations with no selector (@property, a bare @layer order).
    if (atName) out.push(text);
  }
}

/**
 * The app's own CSS, reduced to the rules that style the report.
 *
 * `matches(selector)` answers whether a selector applies to anything the
 * export will contain. Stylesheets the page cannot read (another origin)
 * are skipped rather than failing the export.
 *
 * @param {Iterable<{ cssRules?: any }> | ArrayLike<any>} sheets
 * @param {(selector: string) => boolean} matches
 */
export function collectExportCss(sheets, matches) {
  const out = [];
  for (const sheet of Array.from(sheets ?? [])) {
    let rules;
    try {
      rules = sheet?.cssRules;
    } catch {
      continue;
    }
    collectRules(rules, matches, out);
  }
  return sanitizeExportCss(out.join("\n"));
}

/** Give an inline SVG a viewBox so it scales with its column instead of clipping. */
export function ensureSvgViewBox(svg) {
  if (!svg || svg.hasAttribute("viewBox")) return;
  const width = Number.parseFloat(svg.getAttribute("width") ?? "");
  const height = Number.parseFloat(svg.getAttribute("height") ?? "");
  if (width > 0 && height > 0)
    svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
}

/**
 * A chart as an isolated vector image. An `<img>` of the SVG cannot be
 * redrawn by ECharts (which rewrites its live SVG on every resize, as the
 * switch to the paper's width does) and shares no clip-path ids with the
 * page.
 */
export function chartSnapshotDataUrl(svg) {
  const copy = svg.cloneNode(true);
  ensureSvgViewBox(copy);
  copy.setAttribute("xmlns", "http://www.w3.org/2000/svg");
  copy.removeAttribute("style");
  const text = new XMLSerializer().serializeToString(copy);
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(text)}`;
}

/**
 * Put a frozen snapshot after every drawn chart under `root` for print;
 * `app.css` shows the snapshot and hides the live chart only when printing.
 * Returns a function that removes the snapshots.
 *
 * @param {Element} root
 */
export function snapshotChartsForPrint(root) {
  const added = [];
  const openedFallback = [];
  for (const figure of root.querySelectorAll("[data-report-chart]")) {
    const surface = figure.querySelector(".chart-surface");
    const svg = surface?.querySelector("svg");
    if (!surface || !svg) {
      const details = figure.querySelector("details.chart-data");
      const wasOpen = details ? details.hasAttribute("open") : false;
      if (details && !wasOpen) details.setAttribute("open", "");
      figure.classList.add("anx-print-chart-fallback");
      openedFallback.push([figure, details, wasOpen]);
      continue;
    }
    const img = root.ownerDocument.createElement("img");
    img.className = "chart-print-snapshot";
    img.alt = surface.getAttribute("aria-label") ?? "";
    img.src = chartSnapshotDataUrl(svg);
    surface.after(img);
    surface.classList.add("anx-print-snapshotted");
    added.push([surface, img]);
  }
  return () => {
    for (const [surface, img] of added) {
      img.remove();
      surface.classList.remove("anx-print-snapshotted");
    }
    added.length = 0;
    for (const [figure, details, wasOpen] of openedFallback) {
      figure.classList.remove("anx-print-chart-fallback");
      if (details && !wasOpen) details.removeAttribute("open");
    }
    openedFallback.length = 0;
  };
}

const REMOVED_ELEMENTS =
  "script, noscript, template, iframe, object, embed, link, meta, style, input, select, textarea, dialog";

function absoluteUrl(value, baseUrl) {
  try {
    const url = new URL(value, baseUrl || undefined);
    return ["http:", "https:", "mailto:"].includes(url.protocol)
      ? url.href
      : "";
  } catch {
    return "";
  }
}

/**
 * Turn a clone of a rendered report into static, script-free markup.
 *
 * - Omitted controls, scripts, form controls and embeds are removed.
 * - Buttons become spans with the same classes, so project cards and legend
 *   swatches keep their look without pretending to be clickable.
 * - Event handler attributes and non-web links are dropped; app-relative
 *   links become absolute so they still reach the workspace from a file.
 * - Each chart keeps only its SVG, sized to its column. A chart that never
 *   rendered opens its data table instead, so no values go missing.
 *
 * Mutates and returns `root`.
 * @param {Element} root
 * @param {{ baseUrl?: string }} [options]
 */
export function prepareReportExportClone(root, { baseUrl = "" } = {}) {
  const doc = root.ownerDocument;
  for (const el of root.querySelectorAll(
    `[${EXPORT_OMIT_ATTRIBUTE}], ${REMOVED_ELEMENTS}`,
  ))
    el.remove();

  for (const el of root.querySelectorAll(".chart-print-snapshot")) el.remove();
  for (const figure of root.querySelectorAll("[data-report-chart]")) {
    const surface = figure.querySelector(".chart-surface");
    surface?.classList.remove("anx-print-snapshotted");
    const svg = surface?.querySelector("svg");
    if (!surface || !svg) {
      surface?.remove();
      for (const notice of figure.querySelectorAll(".chart-notice"))
        notice.textContent = "Chart values are listed in the table below.";
      figure.querySelector("details.chart-data")?.setAttribute("open", "");
      continue;
    }
    ensureSvgViewBox(svg);
    svg.removeAttribute("width");
    svg.removeAttribute("height");
    svg.setAttribute(
      "style",
      "display:block;width:100%;height:auto;max-width:100%",
    );
    svg.setAttribute("preserveAspectRatio", "xMidYMid meet");
    surface.replaceChildren(svg);
    surface.removeAttribute("_echarts_instance_");
    surface.setAttribute("style", "height:auto;overflow:visible");
    for (const notice of figure.querySelectorAll(".chart-notice"))
      notice.remove();
  }

  for (const button of root.querySelectorAll("button")) {
    const span = doc.createElement("span");
    for (const { name, value } of Array.from(button.attributes)) {
      if (["type", "disabled", "aria-pressed", "aria-expanded"].includes(name))
        continue;
      span.setAttribute(name, value);
    }
    span.append(...button.childNodes);
    button.replaceWith(span);
  }

  for (const img of root.querySelectorAll("img")) {
    if (/^data:image\//i.test(img.getAttribute("src") ?? "")) continue;
    const alt = img.getAttribute("alt") ?? "";
    if (alt) img.replaceWith(doc.createTextNode(alt));
    else img.remove();
  }

  for (const el of [root, ...root.querySelectorAll("*")]) {
    for (const { name } of Array.from(el.attributes)) {
      const lower = name.toLowerCase();
      if (lower.startsWith("on") || lower === "tabindex" || lower === "srcset")
        el.removeAttribute(name);
    }
    for (const attr of ["href", "xlink:href"]) {
      const value = el.getAttribute(attr);
      if (value === null) continue;
      if (value.startsWith("#")) continue;
      const href = absoluteUrl(value, baseUrl);
      if (!href) {
        el.removeAttribute(attr);
        continue;
      }
      el.setAttribute(attr, href);
      if (el.tagName.toLowerCase() === "a") {
        el.setAttribute("target", "_blank");
        el.setAttribute("rel", "noopener noreferrer");
      }
    }
  }
  return root;
}

/**
 * Styles of the exported file itself: page frame, header, the expanded tab
 * headings, charts that fill their column, and print rules so the file
 * prints to PDF as cleanly as the app does.
 */
export const EXPORT_BASE_CSS = `
*, *::before, *::after { box-sizing: border-box; }
html, body { margin: 0; padding: 0; background: #ffffff; color: #1c1a17; }
body {
  font-family: Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
  font-size: 14px; line-height: 1.5;
  -webkit-print-color-adjust: exact; print-color-adjust: exact;
}
[hidden] { display: none !important; }
.anx-export { max-width: 1200px; margin: 0 auto; padding: 32px 24px 48px; }
.anx-export-header { padding-bottom: 20px; margin-bottom: 24px; border-bottom: 1px solid #e4e0d8; }
.anx-export-header h1 { margin: 0; font-size: 28px; line-height: 1.2; letter-spacing: -0.02em; font-weight: 600; }
.anx-export-summary { margin: 10px 0 0; max-width: 72ch; color: #57524a; font-size: 15px; line-height: 1.6; }
.anx-export-meta { margin: 12px 0 0; color: #6f695f; font-size: 12px; }
.anx-export-meta a { color: inherit; }
.anx-export-footer { margin-top: 40px; padding-top: 12px; border-top: 1px solid #e4e0d8; color: #6f695f; font-size: 11px; }
.anx-export .chart-surface { height: auto !important; overflow: visible !important; }
.anx-export .chart-surface svg { display: block; width: 100%; height: auto; }
.anx-export table { border-collapse: collapse; }
.anx-export a { overflow-wrap: anywhere; }
@media (max-width: 640px) {
  .anx-export { padding: 20px 14px 32px; }
  .anx-export-header h1 { font-size: 22px; }
}
@page { margin: 12mm; }
@media print {
  .anx-export { max-width: none; padding: 0; }
  details.chart-data:not([open]) { display: none; }
  .chart-table-scroll, .report-table-scroll {
    max-height: none !important; overflow: visible !important;
  }
  .chart-table-scroll table, .report-table-scroll table {
    width: 100% !important; table-layout: fixed;
  }
  .chart-table-scroll th, .chart-table-scroll td,
  .report-table-scroll th, .report-table-scroll td {
    min-width: 0 !important; max-width: none !important;
    overflow-wrap: anywhere; word-break: break-word;
  }
  .chart-table-scroll th { position: static !important; }
  [data-report-layout="panel"], figure[data-report-chart], tr,
  .report-layout-section-heading, .report-tab-expanded-heading {
    break-inside: avoid; page-break-inside: avoid;
  }
  .report-layout-section-heading, .report-tab-expanded-heading { break-after: avoid; page-break-after: avoid; }
  a { color: inherit; text-decoration: none; }
}
`;

/**
 * The complete standalone document.
 *
 * A strict Content-Security-Policy makes "no network" a property of the file
 * rather than a hope: nothing in it can fetch a script, stylesheet, font or
 * image from anywhere, and no script runs.
 *
 * @param {{
 *   title: string,
 *   summary?: string,
 *   meta?: string[],
 *   sourceUrl?: string,
 *   exportedAt?: string,
 *   css?: string,
 *   bodyHtml: string,
 * }} input
 */
export function buildStandaloneReportHtml({
  title,
  summary = "",
  meta = [],
  sourceUrl = "",
  exportedAt = "",
  css = "",
  bodyHtml,
}) {
  const safeTitle = escapeHtml(String(title ?? "").trim() || "Report");
  const metaParts = meta
    .map((item) => String(item ?? "").trim())
    .filter(Boolean)
    .map(escapeHtml);
  const href = sourceUrl ? absoluteUrl(sourceUrl, "") : "";
  if (href)
    metaParts.push(
      `<a href="${escapeHtml(href)}" target="_blank" rel="noopener noreferrer">Open in Agent Nexus</a>`,
    );
  const summaryText = String(summary ?? "").trim();
  const csp =
    "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'";
  return `<!DOCTYPE html>
<html lang="en" data-theme="light">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="${csp}">
<meta name="color-scheme" content="light">
<title>${safeTitle}</title>
<style>
${sanitizeExportCss(css)}
</style>
<style>
${EXPORT_BASE_CSS}
</style>
</head>
<body>
<main class="anx-export">
<header class="anx-export-header">
<h1>${safeTitle}</h1>
${summaryText ? `<p class="anx-export-summary">${escapeHtml(summaryText)}</p>\n` : ""}${metaParts.length ? `<p class="anx-export-meta">${metaParts.join(" · ")}</p>\n` : ""}</header>
${bodyHtml}
<footer class="anx-export-footer">Exported from Agent Nexus${exportedAt ? ` on ${escapeHtml(exportedAt)}` : ""}. This file is a static snapshot; live panels show the values read at export time.</footer>
</main>
</body>
</html>
`;
}

/**
 * Mark the path from `root` up to `<body>` for print: every ancestor is
 * flattened (no fixed heights, scroll containers or side columns) and every
 * sibling along the way — navigation, docks, rails, toasts — is hidden. The
 * classes only act inside `@media print` (see `app.css`). Returns a function
 * that removes every mark it added.
 *
 * @param {Element} root
 */
export function markPrintPath(root) {
  const added = [];
  const mark = (el, cls) => {
    if (el.classList.contains(cls)) return;
    el.classList.add(cls);
    added.push([el, cls]);
  };
  const doc = root.ownerDocument;
  mark(doc.documentElement, "anx-print-report");
  mark(root, "anx-print-root");
  let node = root;
  while (node.parentElement) {
    const parent = node.parentElement;
    for (const sibling of Array.from(parent.children))
      if (sibling !== node) mark(sibling, "anx-print-hide");
    if (parent === doc.body) break;
    mark(parent, "anx-print-path");
    node = parent;
  }
  return () => {
    for (const [el, cls] of added) el.classList.remove(cls);
    added.length = 0;
  };
}
