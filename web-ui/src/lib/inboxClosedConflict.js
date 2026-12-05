/** Stable core conflict messages that mean the unsent response cannot land. */
const CLOSED_CONFLICTS = {
  "Ask is no longer open":
    "This ask is no longer open. Discard the unsent response or reload the latest state.",
  "this ask batch has already been answered":
    "This batch has already been answered. Discard the unsent response or reload the latest state.",
};

export function closedConflictReason(err) {
  if (err?.status !== 409 || err?.body?.error?.code !== "conflict") return "";
  const message = String(err?.body?.error?.message ?? "");
  if (CLOSED_CONFLICTS[message]) return CLOSED_CONFLICTS[message];
  if (message.startsWith("batch member ") && message.includes("was withdrawn"))
    return "A question in this batch was withdrawn. Reload the latest state and answer what is still open.";
  return "";
}

export function closedConflict(err) {
  return closedConflictReason(err) !== "";
}
