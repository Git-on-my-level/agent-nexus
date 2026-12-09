import { parseVisualReport } from "$lib/visualReports.js";

/**
 * Preserve loaded dashboard choices while advancing through the API's
 * candidate windows. A later page does not drop a pin the reader already has.
 *
 * @param {object} [current]
 * @param {object} [next]
 */
export function mergeDashboardReports(current, next) {
  const reports = new Map();
  for (const entry of [...(current?.reports || []), ...(next?.reports || [])]) {
    const parsed = parseVisualReport(JSON.stringify(entry.report));
    if (parsed.report)
      reports.set(entry.id, {
        ...entry,
        ...(reports.get(entry.id)?.requested_as
          ? { requested_as: reports.get(entry.id).requested_as }
          : {}),
        report: parsed.report,
      });
  }
  return {
    ...current,
    ...next,
    pinned_ref: current?.pinned_ref ?? next?.pinned_ref ?? null,
    reports: [...reports.values()],
  };
}
