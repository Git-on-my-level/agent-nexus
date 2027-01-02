/**
 * Pure rules for an ask that carries a checklist (`entry.items[]`): the items
 * to show, the verdicts picked so far, and the decide request that seals one
 * verdict per item. Core writes the canonical answer text. No I/O, no DOM.
 */
import { decideBody } from "./inboxDecisionModel.js";

const text = (v) => String(v ?? "").trim();

export const VERDICTS = Object.freeze([
  Object.freeze({ value: "approve", label: "Approve", sealed: "Approved" }),
  Object.freeze({ value: "defer", label: "Defer", sealed: "Deferred" }),
  Object.freeze({ value: "reject", label: "Reject", sealed: "Rejected" }),
]);

/** The verdict for `value`, or null for anything core would refuse. */
export function verdictOf(value) {
  return VERDICTS.find((v) => v.value === value) ?? null;
}

/** Items in core's order. Ids are kept verbatim: they key the answer. */
export function checklistItems(entry) {
  return (Array.isArray(entry?.items) ? entry.items : [])
    .filter((item) => item && text(item.id))
    .map((item) => ({
      id: String(item.id),
      label: text(item.label) || text(item.id),
      detail: text(item.detail),
      consequence: text(item.consequence),
      recommended: verdictOf(item.recommended)?.value ?? "",
    }));
}

/** Where picked verdicts are kept. A revised ask starts over. */
export function verdictDraftKey(entry) {
  return `${entry?.id ?? ""}:${Number(entry?.proposal_revision) || 0}`;
}

/** Only verdicts for items on screen, as the request must send them. */
export function pickedVerdicts(items, verdicts) {
  return Object.fromEntries(
    items
      .filter((item) => verdictOf(verdicts?.[item.id]))
      .map((item) => [item.id, verdicts[item.id]]),
  );
}

/** `verdicts` with every recommendation applied; other picks stay. */
export function withRecommended(items, verdicts = {}) {
  return {
    ...verdicts,
    ...Object.fromEntries(
      items.filter((i) => i.recommended).map((i) => [i.id, i.recommended]),
    ),
  };
}

/** "2 approved, 1 deferred" for a send that core has not confirmed. */
export function verdictCounts(verdicts) {
  const values = Object.values(verdicts ?? {});
  return VERDICTS.map(({ value, sealed }) => [
    values.filter((v) => v === value).length,
    sealed.toLowerCase(),
  ])
    .filter(([count]) => count)
    .map(([count, word]) => `${count} ${word}`)
    .join(", ");
}

/** The decide request for a checklist. Core writes `response_text`. */
export function checklistBody(entry, verdicts, input) {
  const body = decideBody(entry, { index: -1, outcome: "answered" }, input);
  delete body.proposal_index;
  delete body.response_text;
  return { ...body, item_verdicts: verdicts };
}
