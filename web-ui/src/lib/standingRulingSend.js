/**
 * Outbox senders for the Decide actions that keep Decide to decisions:
 *
 *   asks.not_a_decision  send an ask back as "not a decision", and when the
 *                        reader said "always", record that as a ruling
 *   rulings.create       make an answer already sent a standing ruling
 *   rulings.revoke       take a standing ruling back
 *
 *   inbox.skip           clear a decision without deciding it (Decide's
 *                        Skip): outcome skipped, never a ruling
 *   inbox.skip_many      the same for many decisions, sent in chunks through
 *                        POST /inbox/responses with a receipt per item
 *
 * Each is replay-safe. Retiring replays by its request key. Creating a
 * ruling for a question replaces the live one for that question, so a
 * second send leaves one ruling. Revoking twice is a no-op in core. A skip
 * is an inbox response that replays by its idempotency key.
 *
 * Returns undefined for any other operation, so the outbox falls through to
 * its own adapters. Ask policy edits and decisions are in `askPolicySend.js`.
 */
import { sendAskPolicyMutation } from "$lib/askPolicySend.js";
import {
  RULING_CONFIRM,
  reconcileRulingConfirmation,
} from "$lib/rulingConfirmation.js";

export const NOT_A_DECISION = "asks.not_a_decision";
export { RULING_CONFIRM };
export const RULING_CREATE = "rulings.create";
export const RULING_REVOKE = "rulings.revoke";
export const SKIP = "inbox.skip";
export const SKIP_MANY = "inbox.skip_many";

/** Items per POST /inbox/responses; core accepts up to 100. */
export const SKIP_CHUNK = 25;

/** Core's conflict for an ask that closed some other way: nothing to skip. */
const CLOSED_MESSAGES = [
  "Ask is no longer open",
  "this ask batch has already been answered",
];
const closedElsewhere = (error) =>
  error?.status === 409 &&
  ((error?.body?.error?.code === "conflict" &&
    CLOSED_MESSAGES.includes(error?.body?.error?.message)) ||
    // This skip's own key already answered the ask: a skip has no words of
    // the reader's to lose, so it is done.
    error?.body?.error?.code === "idempotency_conflict");

/**
 * A skip tells the requester when it can be told. When core says the
 * requester can't be reached it is recorded without a wake, under its own
 * key: a changed body must never reuse the first one.
 */
async function sendSkip(
  client,
  { item_id: itemId, body, quiet_key: quietKey },
) {
  let result;
  try {
    result = await client.respondInboxItem(itemId, body);
  } catch (error) {
    if (closedElsewhere(error)) return { skipped: false, closed: true };
    if (
      error?.body?.error?.code !== "notification_target_required" ||
      body.notify_mode === "none" ||
      !quietKey
    )
      throw error;
    try {
      result = await client.respondInboxItem(itemId, {
        ...body,
        notify_mode: "none",
        idempotency_key: quietKey,
      });
    } catch (retryError) {
      if (closedElsewhere(retryError)) return { skipped: false, closed: true };
      throw retryError;
    }
  }
  if (!result?.event?.id && !result?.batch_id)
    throw new Error("Skip receipt is incomplete.");
  return { skipped: true };
}

const retryableStatus = (status) =>
  !status || status >= 500 || status === 408 || status === 429;

/**
 * No POST /inbox/responses here: an older core answers a generic 404/405,
 * and a hosted proxy that has not classified the route yet answers 404
 * route_not_available.
 */
const noBatchRoute = (error) =>
  (error?.status === 404 &&
    (error?.body?.error?.message === "endpoint not found" ||
      error?.body?.error?.code === "route_not_available")) ||
  error?.status === 405;

async function respondChunk(client, chunk) {
  try {
    const result = await client.respondInboxItems(
      chunk.map(({ item_id: itemId, body, quiet_key: quietKey }) => ({
        ...body,
        inbox_item_id: itemId,
        ...(quietKey ? { quiet_idempotency_key: quietKey } : {}),
      })),
    );
    if (
      !Array.isArray(result?.results) ||
      result.results.length !== chunk.length
    )
      throw new Error("Skip receipt is incomplete.");
    return result.results;
  } catch (error) {
    if (!noBatchRoute(error)) throw error;
    // One at a time, exactly as a single skip, on a core without the route.
    const results = [];
    for (const item of chunk) {
      try {
        const sent = await sendSkip(client, item);
        results.push({ status: sent.closed ? "closed" : "responded" });
      } catch (itemError) {
        if (retryableStatus(Number(itemError?.status || 0))) throw itemError;
        results.push({
          status: "failed",
          http_status: Number(itemError.status),
          error: itemError?.body?.error,
        });
      }
    }
    return results;
  }
}

export function formatSkipFailureCounts(messages) {
  const counts = new Map();
  for (const reason of messages)
    counts.set(reason, (counts.get(reason) ?? 0) + 1);
  return [...counts]
    .map(
      ([reason, count]) =>
        `${count} ${count === 1 ? "skip" : "skips"}: ${reason}`,
    )
    .join(" · ");
}

/**
 * Skip many decisions: chunks go out until every item is done, and each
 * chunk's receipts are checkpointed so a retry sends only what is left.
 * Items core reports as deferred go in the next chunk. Items core refuses
 * leave the entry needing attention, naming how many and why; a transient
 * refusal retries with backoff.
 */
async function sendSkipMany(client, entry, checkpoint) {
  const items = entry.request.items ?? [];
  const done = { ...(entry.receipt?.done ?? {}) };
  const failed = { ...entry.receipt?.failed };
  const attemptedFailures = [];
  const refused = new Set();
  for (;;) {
    const left = items.filter(
      (item) => !done[item.item_id] && !refused.has(item.item_id),
    );
    if (!left.length) break;
    const chunk = left.slice(0, SKIP_CHUNK);
    const results = await respondChunk(client, chunk);
    let progressed = false;
    results.forEach((result, index) => {
      const id = chunk[index].item_id;
      if (result?.status === "responded" || result?.status === "closed") {
        done[id] = result.status;
        delete failed[id];
        progressed = true;
      } else if (result?.status === "failed") {
        const failure = {
          status: Number(result.http_status || 0),
          code: typeof result.error?.code === "string" ? result.error.code : "",
          message:
            typeof result.error?.message === "string"
              ? result.error.message.slice(0, 300)
              : "",
        };
        failed[id] = failure;
        refused.add(id);
        attemptedFailures.push(failure);
        progressed = true;
      }
    });
    if (progressed) await checkpoint?.({ ...entry.receipt, done, failed });
    else
      throw Object.assign(new Error("No skip was attempted; trying again."), {
        status: 503,
      });
  }
  if (!attemptedFailures.length)
    return { skipped: Object.keys(done).length, done };
  const transient = attemptedFailures.find((failure) =>
    retryableStatus(failure.status),
  );
  const message = formatSkipFailureCounts(
    attemptedFailures.map(
      (failure) => failure.message || "This skip did not go through.",
    ),
  );
  throw Object.assign(
    new Error(message),
    transient
      ? { status: transient.status || 503 }
      : { status: attemptedFailures[0].status, publicMessage: message },
  );
}

export async function sendStandingMutation(client, entry, checkpoint) {
  if (entry.operation === NOT_A_DECISION) {
    const { ask_ref: askRef, body, always } = entry.request;
    const retired = await client.asksRetire(askRef, body);
    if (!retired?.status) throw new Error("Retire receipt is incomplete.");
    if (!always) return { retired: true };
    const made = await client.rulingsCreate({
      ask_ref: askRef,
      kind: "not_a_decision",
    });
    if (!made?.ruling?.id) throw new Error("Ruling receipt is incomplete.");
    return { retired: true, ruling: made.ruling };
  }
  if (entry.operation === RULING_CREATE) {
    const made = await client.rulingsCreate(entry.request.body);
    if (!made?.ruling?.id) throw new Error("Ruling receipt is incomplete.");
    return made;
  }
  if (entry.operation === SKIP) return sendSkip(client, entry.request);
  if (entry.operation === SKIP_MANY)
    return sendSkipMany(client, entry, checkpoint);
  if (entry.operation === RULING_CONFIRM) {
    const { id, body } = entry.request;
    // A saved request from an older UI cannot identify the proposal it showed.
    if (!body.expected_content_digest || !body.expected_status)
      return reconcileRulingConfirmation(client, id, body);
    try {
      const result = await client.rulingsConfirm(id, body);
      if (
        result?.ruling?.ruling_id !== id ||
        !["active", "revoked", "superseded"].includes(result.ruling.status)
      )
        throw new Error("Ruling confirmation receipt is incomplete.");
      return result;
    } catch (error) {
      if (error?.status !== 409 && error?.status !== 404) throw error;
      return reconcileRulingConfirmation(client, id, body, error);
    }
  }
  if (entry.operation === RULING_REVOKE) {
    const result = await client.rulingsRevoke(entry.request.id);
    if (!result?.ruling?.id) throw new Error("Revoke receipt is incomplete.");
    return result;
  }
  return sendAskPolicyMutation(client, entry);
}
