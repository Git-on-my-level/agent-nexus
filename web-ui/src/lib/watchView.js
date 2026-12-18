/**
 * Which Watch tab and layout a URL asks for.
 *
 * Watch holds dashboards: the reader's pinned tabs, any dashboard opened
 * from "More dashboards", and the opt-in built-in Loops and Trends views.
 * `?tab=loops|trends|dashboard` picks a tab; with none, Watch lands on the
 * reader's first pinned tab (`tab: ""`). `?view=board` lays Loops out as a
 * board of state columns.
 *
 * Initiatives moved to `/initiatives`, which owns the swimlane board. Links
 * already sent out still land: `?tab=initiatives`, `?view=lanes`, and the old
 * by-stage `?view=board` / `?layout=board` with no tab go to its Lanes view
 * (`watchRedirect`). `?view=loops` was the Loops tab.
 */

const WATCH_TABS = Object.freeze(["loops", "trends", "dashboard"]);

/** Where an old Initiatives link on Watch now lands. */
export const INITIATIVE_LANES = "/initiatives?view=lanes";

/**
 * The workspace path an old Initiatives link should go to, or `""` when the
 * URL is a Watch view.
 *
 * @param {URLSearchParams} params
 */
export function watchRedirect(params) {
  const wanted = params.get("tab") || "";
  if (wanted === "initiatives") return INITIATIVE_LANES;
  if (wanted || params.get("dashboard")) return "";
  const view = params.get("view") || "";
  return view === "lanes" ||
    view === "board" ||
    params.get("layout") === "board"
    ? INITIATIVE_LANES
    : "";
}

/**
 * @param {URLSearchParams} params
 * @returns {{ tab: "" | "loops" | "trends" | "dashboard", layout: "list" | "board" }}
 */
export function watchView(params) {
  const view = params.get("view") || "";
  const wanted = params.get("tab") || "";
  const tab = WATCH_TABS.includes(wanted)
    ? wanted
    : view === "loops"
      ? "loops"
      : params.get("dashboard")
        ? "dashboard"
        : "";
  const board =
    view === "lanes" || view === "board" || params.get("layout") === "board";
  return { tab, layout: board && tab === "loops" ? "board" : "list" };
}

/**
 * The query patch that shows `layout` on the current tab. Every legacy key
 * is cleared, so the URL only ever carries the current spelling.
 */
export function layoutPatch(layout) {
  return { view: layout === "list" ? "" : layout, layout: "" };
}
