/**
 * The saved operations this build's outbox knows how to send.
 *
 * Tabs of different builds share one device outbox. A tab must never claim
 * work it cannot send: an older tab that met a newer operation used to mark
 * it "needs attention" with "Unknown saved operation", and Retry could not
 * help while that tab kept draining. Now a tab skips any operation missing
 * here and leaves it for a build that knows it, and a build that knows an
 * operation revives rows an older tab gave up on that way.
 *
 * Add an operation here in the same change that teaches `send` it.
 */
import { get, writable } from "svelte/store";
import { PINS_OPERATION } from "$lib/dashboardPins.js";
import { mutationFailure } from "$lib/mutationStatus.js";
import { POLICY_OPERATIONS } from "$lib/askPolicySend.js";

export const KNOWN_OPERATIONS = Object.freeze(
  new Set([
    ...POLICY_OPERATIONS,
    "events.lifecycle",
    "docs.lifecycle",
    "notifications.settings.set",
    "topics.patch",
    "cards.move",
    "cards.patch",
    "asks.reopen",
    PINS_OPERATION,
    "work.move",
    "work.group",
    "work.fold",
    "work.unfold",
    "work.top_level",
    "work.ungroup",
    "work.create",
    "docs.create",
    "docs.patch",
    "docs.revise",
    "artifacts.attachments.create",
    "events.create",
  ]),
);

/**
 * Operations this build will never send again, with what to tell the reader.
 * Permission changes are online-only now: a grant typed into a stale or
 * offline tab must not replay later, so a saved one is shown, not sent.
 */
export const RETIRED_OPERATIONS = Object.freeze({
  "auth.grants.set":
    "Permission changes are no longer saved on this device. Open Access and make this change again.",
  "inbox.controls":
    "That inbox action is no longer saved on this device. Open Inbox and do it again.",
  "inbox.skip":
    "Skipping a decision is no longer saved on this device. Open the thread in Inbox.",
  "inbox.skip_many":
    "Skipping decisions is no longer saved on this device. Open Inbox.",
  "asks.not_a_decision":
    "Sending an ask back is no longer saved on this device. Open the thread in Inbox.",
  "rulings.create":
    "Saving a standing ruling from this device is no longer sent. Open Ask Policy if you still want it.",
  "rulings.revoke":
    "Revoking a ruling from this device is no longer sent. Open Ask Policy.",
  "rulings.confirm":
    "Confirming a ruling from this device is no longer sent. Open Ask Policy.",
});

/**
 * The failure that turns a row into an unsent attention row: a retired
 * operation (never sent again), or `expiredError` for a replay window that
 * ran out. Null when the row is already marked or neither applies.
 */
export function attentionFailure(entry, expiredError) {
  const message = RETIRED_OPERATIONS[entry?.operation];
  if (message && !entry.failure?.retired) {
    const error = Object.assign(new Error(message), { publicMessage: message });
    return { ...mutationFailure(error), retired: true };
  }
  if (expiredError && !entry?.failure?.expired)
    return mutationFailure(expiredError);
  return null;
}

/** The diagnostic an older build saved when it met an operation it lacked. */
export const UNKNOWN_OPERATION = "Unknown saved operation";

export const isKnownOperation = (operation) =>
  KNOWN_OPERATIONS.has(String(operation ?? ""));

/** A row an older tab gave up on only because it lacked this operation. */
export function revivable(entry) {
  return (
    entry?.state === "attention" &&
    entry.failure?.detail === UNKNOWN_OPERATION &&
    isKnownOperation(entry.operation)
  );
}

/**
 * Who recorded a failure. A row this page failed itself is not revived by it
 * again (core said no; the reader decides). A row an older tab marked is
 * revived every time that tab marks it, after the backoff that tab set.
 */
const TAB = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
export function stampFailure(failure, key) {
  clearOlderTabKey(key);
  return { ...failure, tab: TAB };
}

/**
 * A retry of a row an older tab gave up on never writes "pending" outside
 * the send lock: that tab would claim the row and fail it again. The key
 * waits here, in memory, and the next hold of the lock sends it.
 */
const retrying = new Set();
const sentHere = new Set();
export const retryInLock = (entry) => revivable(entry);
export const requestRetry = (key) => void retrying.add(key);
export const retryRequested = (entry) => retrying.has(entry?.key);

/** What the reader can do about an older tab that keeps failing sends. */
export const OLDER_TAB_HELP =
  "An old tab of this app is blocking this. Close your other tabs, then retry.";

/** An older open tab failed a row this page had already sent. */
export const olderTabKeys = writable(new Set());

export function isOlderTabRow(entry, keys) {
  return revivable(entry) || keys.has(entry?.key);
}

function clearOlderTabKey(key) {
  const keys = get(olderTabKeys);
  if (!keys.has(key)) return;
  const next = new Set(keys);
  next.delete(key);
  olderTabKeys.set(next);
}

export function forgetSend(key) {
  retrying.delete(key);
  sentHere.delete(key);
  clearOlderTabKey(key);
}

/** An attention row the outbox may send: retried here, or revived. */
export const sendableAttention = (entry) =>
  entry?.state === "attention" &&
  isKnownOperation(entry.operation) &&
  (retrying.has(entry.key) || (revivable(entry) && entry.failure?.tab !== TAB));

/**
 * Under the send lock: take a due row for sending, or leave it. A retry
 * request is spent on the one send it admits, whatever state another tab
 * left the row in, so later failures back off again.
 */
export function claimSend(entry) {
  if (entry?.state !== "attention") {
    retrying.delete(entry?.key);
    if (entry?.key) sentHere.add(entry.key);
    return true;
  }
  if (!sendableAttention(entry)) return false;
  const retried = retrying.delete(entry.key);
  if (!retried && sentHere.has(entry.key))
    olderTabKeys.update((keys) => new Set([...keys, entry.key]));
  sentHere.add(entry.key);
  return true;
}
