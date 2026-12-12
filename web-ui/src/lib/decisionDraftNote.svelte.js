import { SvelteSet } from "svelte/reactivity";

/**
 * A pick on a thread with a reply draft attaches that draft as the
 * decision's note. The decision block says so ("Includes your draft") and
 * offers a one-click Detach, which sends the choice alone and leaves the
 * draft in the composer. The choice is per (thread row, proposal), so a
 * click and a number-key pick send the same body.
 */
const detached = new SvelteSet();
const slot = (rowKey, proposalId) => `${rowKey}\u0000${proposalId}`;

export const DRAFT_EXCERPT_MAX = 60;

/** One short line of the draft for the indicator, or "". */
export function draftExcerpt(draft, max = DRAFT_EXCERPT_MAX) {
  const flat = String(draft ?? "")
    .replace(/\s+/g, " ")
    .trim();
  const chars = [...flat];
  if (chars.length <= max) return flat;
  return `${chars
    .slice(0, max - 1)
    .join("")
    .trimEnd()}…`;
}

export function isDraftDetached(rowKey, proposalId) {
  return detached.has(slot(rowKey, proposalId));
}

export function setDraftDetached(rowKey, proposalId, on) {
  const id = slot(rowKey, proposalId);
  if (on) detached.add(id);
  else detached.delete(id);
}

/** The note a pick carries: the trimmed draft, unless the reader detached it. */
export function decisionNote(rowKey, proposalId, draft) {
  if (isDraftDetached(rowKey, proposalId)) return "";
  return String(draft ?? "").trim();
}

/** Test hook: forget every detach choice. */
export function resetDraftDetachments() {
  detached.clear();
}
