/**
 * Layout contract between the thread timeline and the docked composer.
 *
 * The composer (with its recipient, check-in and repeat notices) sits under
 * the timeline and its height changes while the reader works: a notice
 * appears after the roster loads, the box grows on focus, a draft wraps.
 * The timeline must always keep the last message and the open decision's
 * options clear of it:
 *
 * - `timelineClearance` is the bottom padding the scroller reserves: a
 *   base gap, the floating "Jump to the decision" chip when it can show,
 *   and the bottom fade mask, so nothing ends up under the chip or faded.
 * - `scrollPaddingFor` is the `scroll-padding-bottom` so keyboard focus and
 *   `scrollIntoView` land an option above that same band.
 * - `pinnedScrollTop` keeps a reader who was at the bottom at the bottom
 *   when the dock grows (the scroller shrinks under them), and leaves a
 *   reader who scrolled up where they are.
 *
 * Pure; the reader measures and applies.
 */

/** Gap between the last timeline item and the composer, in px. */
export const BASE_CLEARANCE = 24;
/** The bottom fade mask on `.thread-scroll`, in px. */
export const FADE_MASK = 20;
/** The jump chip floats `bottom: calc(100% + 4px)` over the timeline. */
export const JUMP_CHIP = 36 + 4;
/** Within this many px of the end counts as "at the bottom". */
export const PIN_SLOP = 32;

const px = (value) => {
  const n = Number(value);
  return Number.isFinite(n) && n > 0 ? n : 0;
};

/**
 * Bottom padding the timeline reserves above the composer.
 * @param {{ chip?: boolean, extra?: number }} [opts]
 */
export function timelineClearance({ chip = false, extra = 0 } = {}) {
  return Math.round(
    BASE_CLEARANCE + FADE_MASK + (chip ? JUMP_CHIP : 0) + px(extra),
  );
}

/** `scroll-padding-bottom` for the timeline, so focus never lands under the fade or chip. */
export function scrollPaddingFor(opts = {}) {
  return timelineClearance(opts) + BASE_CLEARANCE;
}

/**
 * The scrollTop that keeps the reader's place after the dock changed
 * height, or null when nothing should move.
 *
 * @param {{ scrollTop: number, scrollHeight: number, clientHeight: number }} now
 *   the scroller after the resize
 * @param {number} previousClientHeight the scroller's height before it
 * @returns {number | null}
 */
export function pinnedScrollTop(now, previousClientHeight) {
  const top = px(now?.scrollTop);
  const height = px(now?.scrollHeight);
  const client = px(now?.clientHeight);
  const before = px(previousClientHeight);
  if (!height || !client || !before || before === client) return null;
  // Where the bottom edge was before the scroller changed height.
  const gapBefore = height - (top + before);
  if (gapBefore > PIN_SLOP) return null;
  const target = Math.max(0, height - client);
  return Math.abs(target - top) < 1 ? null : target;
}
