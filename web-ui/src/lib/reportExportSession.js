/**
 * Browser side of report export: put the page into its export state, wait
 * for every chart to draw, then print or download a standalone file, and
 * put the page back the way the reader left it.
 */
import { tick } from "svelte";
import {
  buildStandaloneReportHtml,
  collectExportCss,
  exportDateStamp,
  markPrintPath,
  prepareReportExportClone,
  reportExportFilename,
  snapshotChartsForPrint,
} from "./reportExport.js";
import { reportExport } from "./reportExportState.svelte.js";

const CHART_WAIT_MS = 5000;
const PRINT_RESTORE_FALLBACK_MS = 60_000;

const nextFrame = () =>
  new Promise((resolve) => window.requestAnimationFrame(() => resolve()));

/** Every chart under `root` has drawn (or failed and fallen back to its table). */
function chartsSettled(root) {
  return [...root.querySelectorAll("[data-report-chart]")].every(
    (figure) => figure.getAttribute("data-chart-state") !== "pending",
  );
}

/**
 * Expand the report and switch to the light theme for capture.
 *
 * Charts read their colours from the theme, so a dark-mode reader would
 * otherwise print pale axis labels on white paper. The previous theme comes
 * back on `restore()`.
 *
 * @param {() => Element | null} getRoot the element whose charts to wait for
 * @returns {Promise<() => void>} restore
 */
export async function enterReportExport(getRoot) {
  const html = document.documentElement;
  const previousTheme = html.dataset.theme;
  html.dataset.theme = "light";
  reportExport.expanded = true;
  let restored = false;
  const restore = () => {
    if (restored) return;
    restored = true;
    reportExport.expanded = false;
    if (previousTheme === undefined) delete html.dataset.theme;
    else html.dataset.theme = previousTheme;
  };
  try {
    await tick();
    const deadline = Date.now() + CHART_WAIT_MS;
    // Two frames so the theme observer and the chart effects both run, then
    // until every newly mounted chart (a tab that was hidden) has drawn.
    await nextFrame();
    await nextFrame();
    while (Date.now() < deadline) {
      await tick();
      const root = getRoot();
      if (!root || chartsSettled(root)) break;
      await nextFrame();
    }
    await nextFrame();
  } catch (error) {
    restore();
    throw error;
  }
  return restore;
}

/**
 * Print the element `getRoot()` returns, with the whole report expanded.
 * The browser's dialog offers "Save as PDF".
 *
 * @param {() => Element | null} getRoot
 */
export async function printReport(getRoot, { getIdentity } = {}) {
  const initialIdentity = getIdentity?.();
  const restoreExport = await enterReportExport(getRoot);
  const root = getRoot();
  if (!root || (getIdentity && getIdentity() !== initialIdentity)) {
    restoreExport();
    return;
  }
  const unsnapshot = snapshotChartsForPrint(root);
  const unmark = markPrintPath(root);
  let fallback = 0;
  const restore = () => {
    window.clearTimeout(fallback);
    window.removeEventListener("afterprint", restore);
    unmark();
    unsnapshot();
    restoreExport();
  };
  window.addEventListener("afterprint", restore);
  // Some mobile browsers never fire `afterprint`; do not leave the page
  // expanded and in light mode for good.
  fallback = window.setTimeout(restore, PRINT_RESTORE_FALLBACK_MS);
  try {
    window.print();
  } catch {
    restore();
  }
}

/**
 * Keyboard printing (⌘/Ctrl+P) skips the menu, and `beforeprint` cannot wait
 * for charts to redraw. It still gets a clean page: the chrome is hidden and
 * charts scale to the paper, showing the tab the reader has open.
 *
 * @param {() => Element | null} getRoot
 * @returns {() => void} uninstall
 */
export function installPrintShortcutCleanup(getRoot) {
  let undo = null;
  const before = () => {
    const root = getRoot();
    if (!root || root.classList.contains("anx-print-root")) return;
    const unsnapshot = snapshotChartsForPrint(root);
    const unmark = markPrintPath(root);
    undo = () => {
      unmark();
      unsnapshot();
    };
  };
  const after = () => {
    undo?.();
    undo = null;
  };
  window.addEventListener("beforeprint", before);
  window.addEventListener("afterprint", after);
  return () => {
    window.removeEventListener("beforeprint", before);
    window.removeEventListener("afterprint", after);
    after();
  };
}

function selectorMatcher(root) {
  const html = document.documentElement;
  const body = document.body;
  return (selector) =>
    root.matches(selector) ||
    root.querySelector(selector) !== null ||
    html.matches(selector) ||
    body.matches(selector);
}

/**
 * Build the standalone HTML for the report under `getRoot()` and download it.
 *
 * @param {{
 *   getRoot: () => Element | null,
 *   title: string,
 *   summary?: string,
 *   meta?: string[],
 *   sourceUrl?: string,
 * }} input
 */
export async function downloadReportHtml({
  getRoot,
  getIdentity,
  title,
  summary = "",
  meta = [],
  sourceUrl = "",
}) {
  const initialIdentity = getIdentity?.();
  const restore = await enterReportExport(getRoot);
  let html;
  try {
    if (getIdentity && getIdentity() !== initialIdentity) {
      throw new Error("The document changed while preparing the export.");
    }
    const root = getRoot();
    if (!root) throw new Error("The report is not on the page.");
    const css = collectExportCss(document.styleSheets, selectorMatcher(root));
    const clone = prepareReportExportClone(root.cloneNode(true), {
      baseUrl: window.location.href,
    });
    const now = new Date();
    html = buildStandaloneReportHtml({
      title,
      summary,
      meta,
      sourceUrl,
      exportedAt: `${exportDateStamp(now)} ${now.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`,
      css,
      bodyHtml: clone.outerHTML,
    });
  } finally {
    restore();
  }
  const blob = new Blob([html], { type: "text/html;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = reportExportFilename(title);
  link.rel = "noopener";
  link.style.display = "none";
  document.body.append(link);
  link.click();
  link.remove();
  // Revoked after the click has been handed to the download manager.
  window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
}
