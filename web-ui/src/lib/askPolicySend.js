/**
 * Outbox senders for the workspace ask policy:
 *
 *   asks.policy.edit     save "How I like to be asked" (PUT /ask-policy),
 *                        including restoring an older version
 *   asks.policy.confirm  accept a proposed version from Decide
 *   asks.policy.reject   turn a proposed version down
 *
 * Replay: an edit carries the `base_version` it was made from, so core
 * applies it at most once; a second send after a lost receipt meets 409.
 * The sender then reads the active version back, and when it is exactly
 * what was sent (same base, notes, note and rules as core stores them) the
 * edit is confirmed rather than reported as a conflict. Confirm and reject
 * return the version unchanged when it is already in the wanted state.
 *
 * Returns undefined for any other operation, so the outbox falls through.
 */
import { sameRules } from "$lib/askPolicy.js";

export const POLICY_EDIT = "asks.policy.edit";
export const POLICY_CONFIRM = "asks.policy.confirm";
export const POLICY_REJECT = "asks.policy.reject";
export const POLICY_OPERATIONS = [POLICY_EDIT, POLICY_CONFIRM, POLICY_REJECT];

export const policyEditConflict = (entry) =>
  entry?.operation === POLICY_EDIT &&
  entry.state === "attention" &&
  Number(entry.failure?.status) === 409;

const DECIDED = {
  [POLICY_CONFIRM]: ["active"],
  [POLICY_REJECT]: ["rejected"],
};

/** The active version is the edit this request sent. */
export function editLanded(active, body) {
  return (
    active?.status === "active" &&
    Number(active.version) > Number(body.base_version) &&
    Number(active?.base_version) === Number(body.base_version) &&
    String(active?.notes_md ?? "") === String(body.notes_md ?? "") &&
    String(active?.change_note ?? "") === String(body.change_note ?? "") &&
    sameRules(active?.rules, body.rules)
  );
}

async function sendEdit(client, body) {
  let result;
  try {
    result = await client.putAskPolicy(body);
  } catch (error) {
    if (Number(error?.status) !== 409) throw error;
    const current = await client.getAskPolicy();
    if (editLanded(current?.active, body)) return current.active;
    throw error;
  }
  if (!Number(result?.version) || result.status !== "active")
    throw new Error("Policy receipt is incomplete.");
  return result;
}

async function sendDecision(client, entry) {
  const { version, body } = entry.request;
  const result =
    entry.operation === POLICY_CONFIRM
      ? await client.confirmAskPolicy(version, body ?? {})
      : await client.rejectAskPolicy(version, body ?? {});
  if (
    Number(result?.version) !== Number(version) ||
    !DECIDED[entry.operation].includes(result.status)
  )
    throw new Error("Policy decision receipt is incomplete.");
  return result;
}

export async function sendAskPolicyMutation(client, entry) {
  if (entry.operation === POLICY_EDIT)
    return sendEdit(client, entry.request.body);
  if (entry.operation === POLICY_CONFIRM || entry.operation === POLICY_REJECT)
    return sendDecision(client, entry);
  return undefined;
}
