export const RULING_CONFIRM = "rulings.confirm";

export function needsRulingReview(entry) {
  return entry?.operation === RULING_CONFIRM && entry.state === "attention";
}

function reviewError(message, ruling = null) {
  return Object.assign(new Error(message), {
    publicMessage: message,
    rulingReview: ruling && {
      title: ruling.question,
      body: ruling.body,
      status: ruling.status,
      mode: ruling.matcher?.mode,
      supersededBy: ruling.superseded_by,
    },
  });
}

/** Reconcile from the scoped decision lookup. A status code alone proves
 * neither delivery nor that the proposal has left Decide. */
async function reconcile(client, id, body, error) {
  let current;
  try {
    const result = await client.getBriefDecision(`ruling:${id}`);
    current = result?.decision?.ruling_proposal;
  } catch (readError) {
    if (readError.status === 404)
      throw reviewError("This proposal is no longer available.");
  }
  if (current?.ruling_id !== id)
    throw reviewError(
      "Open the latest ruling to review your saved confirmation.",
    );
  if (
    body.expected_content_digest &&
    current.content_digest !== body.expected_content_digest
  )
    throw reviewError(
      "This proposal changed after you chose to confirm it.",
      current,
    );
  if (current.status === "active") {
    const mode = body.mode || (current.matcher ? "shadow" : undefined);
    if (
      body.expected_content_digest &&
      (current.matcher?.mode || undefined) === mode
    )
      return { ruling: current };
    throw reviewError("This ruling already has a recorded decision.", current);
  }
  if (current.status !== "proposed")
    throw reviewError("This proposal is closed.", current);
  if (
    ["ruling_relation_changed", "needs_relation"].includes(
      error.body?.error?.code,
    )
  )
    throw reviewError(
      "A related ruling changed. The proposer needs to revise this proposal before it can be confirmed.",
      current,
    );
  throw reviewError(
    "This proposal is still open. Review it before confirming again.",
    current,
  );
}

export async function sendRulingConfirmation(client, { id, body }) {
  try {
    const result = await client.rulingsConfirm(id, body);
    if (
      result?.ruling?.ruling_id !== id ||
      !["active", "revoked", "superseded"].includes(result.ruling.status)
    )
      throw new Error("Ruling confirmation receipt is incomplete.");
    return result;
  } catch (error) {
    if (error.status !== 409 && error.status !== 404) throw error;
    return reconcile(client, id, body, error);
  }
}
