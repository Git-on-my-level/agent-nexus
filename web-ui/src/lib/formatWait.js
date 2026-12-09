import { formatElapsed } from "$lib/time/format.js";

/**
 * How long something has waited: "41m", "3h 12m", "2d 4h".
 * A duration, not a timestamp.
 *
 * @param {number} ms
 */
export function formatWait(ms) {
  return formatElapsed(ms);
}
