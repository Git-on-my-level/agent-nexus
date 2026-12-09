/** `GET /work` page size (contract maximum) and how many rows a list will read. */
export const WORK_PAGE_LIMIT = 200;
export const WORK_ROW_CAP = 2000;

/** Full `human=1` rescans follow live events at most this often. */
const HUMAN_LIVE_REFRESH_MS = 10_000;

/**
 * Delay before the next full human-filter rescan. `0` means run now.
 *
 * @param {number} now
 * @param {number} lastAt
 * @param {number} [interval]
 */
export function humanLiveRefreshDelay(
  now,
  lastAt,
  interval = HUMAN_LIVE_REFRESH_MS,
) {
  const elapsed = Number(now) - Number(lastAt || 0);
  if (!Number.isFinite(elapsed) || elapsed >= interval) return 0;
  return interval - elapsed;
}
