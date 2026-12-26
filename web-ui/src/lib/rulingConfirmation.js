export const RULING_CONFIRM = "rulings.confirm";

export function needsRulingReview(entry) {
  return entry?.operation === RULING_CONFIRM && entry.state === "attention";
}
