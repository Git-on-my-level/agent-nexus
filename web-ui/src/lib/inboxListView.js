/**
 * What the thread list body shows. Before the first read lands, and while a
 * mailbox with nothing remembered loads, it shows quiet skeleton rows rather
 * than an empty-state line or a "0" count that would flash and then vanish.
 * Pure.
 *
 * @param {{ loaded?: boolean, loading?: boolean, error?: string, rowCount?: number, hasFilters?: boolean }} s
 * @returns {"skeleton" | "error" | "rows" | "no-match" | "empty"}
 */
export function listViewState({
  loaded = false,
  loading = false,
  error = "",
  rowCount = 0,
  hasFilters = false,
} = {}) {
  if (rowCount > 0) return "rows";
  if (error && !loading) return "error";
  if (loading || !loaded) return "skeleton";
  return hasFilters ? "no-match" : "empty";
}

/** Whether the header may show a thread count yet (never a provisional 0). */
export function showListCount({ loaded = false, loading = false, count = 0 }) {
  return loaded && !(loading && !count) && count > 0;
}

/** Skeleton row widths: varied so the placeholder reads as a list, not a bar. */
export const SKELETON_ROWS = Object.freeze([
  { subject: 78, meta: 46 },
  { subject: 64, meta: 38 },
  { subject: 86, meta: 52 },
  { subject: 58, meta: 34 },
  { subject: 72, meta: 44 },
]);
