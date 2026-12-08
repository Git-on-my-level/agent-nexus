/**
 * Geometry for the floating "Comment" pill that follows a text selection in
 * a document body (Google Docs style). Pure DOM reads, no state.
 */

/** True when every range of `sel` sits inside `root`. */
export function isSelectionInside(sel, root) {
  if (!sel || sel.isCollapsed || !root) return false;
  for (let i = 0; i < sel.rangeCount; i++) {
    if (!root.contains(sel.getRangeAt(i).commonAncestorContainer)) {
      return false;
    }
  }
  return true;
}

/**
 * Whether the live selection runs forward (anchor→focus) or backward. The
 * pill anchors at the *end* of the gesture, where the pointer or caret came
 * to rest, rather than at the far edge of a multi-line bounding box.
 */
export function isSelectionForward(sel) {
  if (!sel?.anchorNode || !sel?.focusNode) return true;
  if (sel.anchorNode === sel.focusNode) {
    return sel.anchorOffset <= sel.focusOffset;
  }
  const pos = sel.anchorNode.compareDocumentPosition(sel.focusNode);
  if (pos & Node.DOCUMENT_POSITION_FOLLOWING) return true;
  if (pos & Node.DOCUMENT_POSITION_PRECEDING) return false;
  return true;
}

const PILL_GAP_Y = 6;
const PILL_HEIGHT = 32;
const PILL_WIDTH_EST = 110;

function anchorRectFor(range, forward) {
  // For wrapped selections `getBoundingClientRect()` is the widest line, so
  // the pill would leap to the far margin. Walk the per-line rects and pin
  // to the line where the selection ends instead.
  const list = Array.from(range.getClientRects() ?? []);
  const visible = (r) => r.width > 0 || r.height > 0;
  let rect = forward ? list.findLast(visible) : list.find(visible);
  // Word selection often appends a 0×0 caret rect; the bounding box is the
  // stable fallback.
  if (!rect || !visible(rect)) rect = range.getBoundingClientRect();
  return rect && visible(rect) ? rect : null;
}

/**
 * Viewport coordinates (`position: fixed`) for the pill: below the last line
 * of a forward selection, above the first line of a backward one, clamped to
 * the viewport. Null when there is no usable selection or it has scrolled
 * out of sight.
 */
export function selectionPillPosition(sel) {
  if (!sel || sel.rangeCount === 0) return null;
  const forward = isSelectionForward(sel);
  const rect = anchorRectFor(sel.getRangeAt(sel.rangeCount - 1), forward);
  if (!rect) return null;
  const doc = window.document.documentElement;
  const viewportWidth = doc?.clientWidth || window.innerWidth || 0;
  const viewportHeight = doc?.clientHeight || window.innerHeight || 0;
  if (rect.bottom < 0 || rect.top > viewportHeight) return null;
  const top = forward
    ? rect.bottom + PILL_GAP_Y
    : rect.top - PILL_GAP_Y - PILL_HEIGHT;
  const left = forward ? rect.right - 8 : rect.left - PILL_WIDTH_EST + 8;
  const clamp = (value, max) =>
    max > 0 ? Math.min(max, Math.max(8, value)) : Math.max(8, value);
  return {
    top: clamp(top, viewportHeight - PILL_HEIGHT - 8),
    left: clamp(left, viewportWidth - PILL_WIDTH_EST - 8),
  };
}
