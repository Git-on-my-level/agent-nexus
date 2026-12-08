/**
 * Skip on Decide: clear decisions without deciding them, one or all at once.
 *
 * A skip is not an answer and not a ruling. Each skipped ask is closed with
 * outcome `skipped` and a note telling the requester nothing was decided, so
 * it can carry on with its default or ask again later. Nothing is recorded
 * that would stop the same question coming back.
 *
 * Skipping is journaled at once, then waits a few seconds behind an Undo,
 * like an answer. Each chunk then goes into the durable outbox
 * (`mutationOutbox.js`) as its own entry, sent through
 * POST /inbox/responses with a receipt per item, so a reload, a crash or a
 * dropped connection never loses it, a retry sends only what is left, and a
 * failure brings back only the rows that did not go through.
 */
import { derived, get, writable } from "svelte/store";
import { refreshBrief } from "$lib/briefStore.js";
import {
  enqueueLocalMutation,
  mutationConfirmations,
  mutationOutbox,
  retryMutation,
} from "$lib/mutationOutbox.js";
import { randomUUID, replayExpired } from "$lib/replayPolicy.js";
import { localWorkScope, canUseLocalWorkScope } from "$lib/localWorkScope.js";
import {
  journalRecords,
  listLocalWork,
  localWorkEpoch,
  saveLocalWork,
} from "$lib/localWorkStore.js";
import { sha256PureJsHex } from "$lib/cryptoFallback.js";
import { isOlderTabRow, retryRequested } from "$lib/outboxOperations.js";
import {
  SKIP,
  SKIP_CHUNK,
  SKIP_MANY,
  formatSkipFailureCounts,
} from "$lib/standingRulingSend.js";

export { SKIP, SKIP_MANY };

/** What the requester reads. It says plainly that nothing was decided. */
export const SKIP_REASON =
  "Skipped without a decision. Nothing was ruled. Continue on your stated default if it is reversible, or ask again later if this still needs a decision.";

export const SKIP_UNDO_MS = 5_000;

export const skipTarget = (itemId) => `skip:${itemId}`;

/** The ticked set with this item flipped. */
export function toggledPick(picked, id) {
  const next = new Set(picked);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  return next;
}
const skipManyTarget = (batch) => `skip-many:${batch}`;

/**
 * Asks, reviews, grouped asks and curation proposals answer through
 * POST /inbox/{id}/respond, so they can be skipped. An access or host
 * request and a PM decision have their own routes and outcomes, and stay.
 */
export function canSkip(decision) {
  if (!decision?.inboxItemId) return false;
  if (!["ask", "review"].includes(decision.kind)) return false;
  return !decision.accessRequestId;
}

/** Asks and reviews can be skipped. Ruling proposals can be selected to dismiss. */
export function canPick(decision) {
  if (
    decision?.kind === "ruling_proposal" &&
    decision.rulingProposal?.ruling_id
  )
    return true;
  return canSkip(decision);
}

function skipRequest(decision) {
  // Core wakes only an agent requester; anyone else reads it from their asks.
  const notify = decision.requestedBy?.kind === "agent" ? "original" : "none";
  const digest = sha256PureJsHex(
    new TextEncoder().encode(decision.inboxItemId),
  );
  return {
    item_id: decision.inboxItemId,
    body: {
      response_text: SKIP_REASON,
      outcome: "skipped",
      notify_mode: notify,
      idempotency_key: `decide-skip-v1:${digest}`,
    },
    quiet_key: `decide-skip-quiet-v1:${digest}`,
  };
}

/**
 * The skip waiting behind Undo: `{ batch, scope, ids, deadline }`, or null.
 * Only the latest skip is undoable; a newer one sends the earlier one first.
 *
 * The frozen requests are journaled under `skip-pending` the moment the
 * reader skips, before the window starts, so a crash or a killed tab inside
 * the window cannot lose them: `recoverPendingSkips` sends whatever is past
 * its deadline the next time this reader opens the workspace. Undo deletes
 * the journal entry. Sign-out moves the scope's epoch, which discards it.
 */
export const PENDING_KIND = "skip-pending";
export const pendingSkip = writable(null);
let timer = null;
let current = null;
let recovered = null;
const retries = new Set();
export const skipSaveFailures = writable(0);

/** Each chunk has its own outbox row and confirmation target. */
function frozenEntry(decisions, batch, href) {
  const count = decisions.length;
  return {
    key: randomUUID(),
    target: skipManyTarget(batch),
    operation: SKIP_MANY,
    href,
    title: count === 1 ? "Skip without deciding" : `Skip ${count} decisions`,
    preview:
      count === 1
        ? decisions[0].title
        : decisions.map((decision) => decision.title).join("\n"),
    request: { items: decisions.map(skipRequest) },
  };
}

/** Skip these decisions after the undo window. Returns how many will go. */
export function skipDecisions(decisions, { href = "" } = {}) {
  const scope = get(localWorkScope);
  if (!canUseLocalWorkScope(scope)) return 0;
  const requested = new Map(
    (decisions ?? [])
      .filter(canSkip)
      .map((decision) => [decision.inboxItemId, decision]),
  );
  const outbox = get(mutationOutbox).filter(
    (entry) => !entry.scope || entry.scope === scope,
  );
  const pending = current?.scope === scope ? current : null;
  const held = new Set(skippingItemIds(pending, outbox));
  // Read the synchronous journal too, since another tab may still be in Undo.
  const queued = new Set(outbox.map((entry) => entry.key));
  const epoch = localWorkEpoch(scope);
  const records = new Map(recovered?.scope === scope ? recovered.records : []);
  for (const record of journalRecords()) {
    if (
      record.scope !== scope ||
      record.kind !== PENDING_KIND ||
      record.epoch !== epoch
    )
      continue;
    if (record.updatedAt >= (records.get(record.target)?.updatedAt ?? 0))
      records.set(record.target, record);
  }
  for (const record of records.values())
    if (!record.deleted)
      for (const entry of record.value?.entries ?? [])
        if (!queued.has(entry.key))
          for (const id of coveredIds(entry)) held.add(id);
  for (const id of held) requested.delete(id);
  const retried = new Set();
  const stuck = new Set();
  for (const entry of stuckSkips(outbox)) {
    const ids = unsentIds(entry);
    if (!ids.some((id) => requested.has(id))) continue;
    for (const id of ids) stuck.add(id);
    if (retrySkip(entry)) for (const id of ids) retried.add(id);
  }
  const chosen = [...requested.values()].filter(
    (decision) => !stuck.has(decision.inboxItemId),
  );
  if (!chosen.length) return retried.size;
  if (current) void flushSkip();
  const batch = randomUUID();
  const deadline = Date.now() + SKIP_UNDO_MS;
  const entries = [];
  for (let offset = 0; offset < chosen.length; offset += SKIP_CHUNK) {
    entries.push(
      frozenEntry(
        chosen.slice(offset, offset + SKIP_CHUNK),
        `${batch}:${offset}`,
        href,
      ),
    );
  }
  let saved;
  try {
    // Writes the synchronous journal now; storage failure stops the skip.
    saved = saveLocalWork(scope, PENDING_KIND, batch, { entries, deadline });
  } catch {
    skipSaveFailures.set(chosen.length);
    return retried.size;
  }
  void saved.catch(() => {});
  current = {
    batch,
    scope,
    entries,
    ids: chosen.map((decision) => decision.inboxItemId),
    deadline,
  };
  pendingSkip.set({ ids: current.ids, deadline });
  timer = setTimeout(() => void flushSkip(), SKIP_UNDO_MS);
  return chosen.length + retried.size;
}

function forgetPending(scope, batch, reason) {
  try {
    void saveLocalWork(scope, PENDING_KIND, batch, null, {
      deletionReason: reason,
    }).catch(() => {});
  } catch {
    // Signed out: the epoch already discarded it.
  }
}

/** Take back the waiting skip. Returns its item ids, or null. */
export function undoSkip() {
  if (!current) return null;
  const { ids, scope, batch } = current;
  clearTimeout(timer);
  timer = null;
  current = null;
  pendingSkip.set(null);
  forgetPending(scope, batch, "undo");
  if (recovered?.scope === scope) recovered.records.delete(batch);
  return ids;
}

/**
 * Hand a journaled batch to the outbox, under the keys frozen when the
 * reader skipped. Sending a batch twice (two tabs recovering at once) reuses
 * the same outbox keys and idempotency keys, so core records each skip once.
 */
async function sendBatch(scope, batch, entries) {
  watchSkipConfirmations();
  const saved = await Promise.allSettled(
    entries.map((entry) => enqueueLocalMutation(entry)),
  );
  const failed = saved.reduce(
    (sum, result, index) =>
      result.status === "rejected"
        ? sum + (entries[index].request?.items?.length ?? 1)
        : sum,
    0,
  );
  skipSaveFailures.set(failed);
  // Keep the journal until every entry is in the outbox.
  if (!failed) {
    forgetPending(scope, batch, "sent");
    if (recovered?.scope === scope) recovered.records.delete(batch);
  }
}

/** Send the waiting skip now (window closed, page left). */
export async function flushSkip() {
  if (!current) return;
  const { scope, batch, entries } = current;
  clearTimeout(timer);
  timer = null;
  current = null;
  // The reader moved to another workspace inside the window. The outbox
  // writes to the active one, so the journaled skip waits until this reader
  // is back there; sign-out discards it.
  // Enqueue publishes each chunk synchronously before awaiting persistence.
  const sending =
    scope === get(localWorkScope) ? sendBatch(scope, batch, entries) : null;
  pendingSkip.set(null);
  await sending;
}

/**
 * Send journaled skips whose undo window has closed: left behind by a crash,
 * a killed tab, or a workspace switch. One still inside its window (this
 * tab's own, or another tab's) is left alone; the timer sends it.
 */
export async function recoverPendingSkips() {
  const scope = get(localWorkScope);
  if (!canUseLocalWorkScope(scope)) return;
  let records = [];
  try {
    records = await listLocalWork(scope, PENDING_KIND);
  } catch {
    return;
  }
  if (scope !== get(localWorkScope)) return;
  recovered = {
    scope,
    records: new Map(records.map((record) => [record.target, record])),
  };
  for (const record of records) {
    const { entries, deadline } = record.value ?? {};
    if (record.target === current?.batch || !Array.isArray(entries)) continue;
    if (Number(deadline) > Date.now()) {
      clearTimeout(recoveryTimer);
      recoveryTimer = setTimeout(
        () => void recoverPendingSkips(),
        deadline - Date.now() + 50,
      );
      continue;
    }
    if (scope !== get(localWorkScope)) return;
    await sendBatch(scope, record.target, entries);
  }
}

let stopRecovery = null;
let recoveryTimer = null;
/** Idempotent: recover on mount and whenever the reader's scope changes. */
export function watchPendingSkips() {
  if (stopRecovery) return;
  watchSkipConfirmations();
  stopRecovery = localWorkScope.subscribe(() => {
    void recoverPendingSkips();
  });
}

const isSkip = (entry) =>
  entry?.operation === SKIP || entry?.operation === SKIP_MANY;

/** Item ids a skip entry covers, or, once it needs the reader, has sent. */
function coveredIds(entry, { sentOnly = false } = {}) {
  if (entry.operation === SKIP)
    return sentOnly ? [] : [String(entry.target ?? "").slice(5)];
  const items = entry.request?.items ?? [];
  const done = entry.receipt?.done ?? {};
  return items
    .map((item) => item.item_id)
    .filter((id) => !sentOnly || done[id]);
}

/**
 * Item ids being skipped: behind Undo, waiting to send, sending, or
 * confirmed. Decide drops those rows at once; a send that needs the reader
 * (`attention`) brings back only the rows it has not sent.
 */
export function skippingItemIds(pending, outbox, confirmations) {
  const ids = [...(pending?.ids ?? [])];
  for (const entry of outbox ?? []) {
    if (!isSkip(entry)) continue;
    ids.push(...coveredIds(entry, { sentOnly: entry.state === "attention" }));
  }
  for (const [target, row] of Object.entries(confirmations ?? {})) {
    if (target.startsWith(skipTarget("")))
      ids.push(target.slice(skipTarget("").length));
    else if (target.startsWith(skipManyTarget("")) && row)
      ids.push(...coveredIds(row));
  }
  return ids.filter(Boolean);
}

/** Skips the outbox could not send and that need the reader. */
export function stuckSkips(outbox) {
  return (outbox ?? []).filter(
    (entry) => isSkip(entry) && entry.state === "attention",
  );
}

/** The still-unsent members of a stuck entry. */
function unsentIds(entry) {
  return coveredIds(entry).filter((id) => id && !entry.receipt?.done?.[id]);
}

export function stuckSkipCount(stuck) {
  return new Set((stuck ?? []).flatMap(unsentIds)).size;
}

export function stuckSkipReasons(stuck, olderKeys) {
  const reasons = new Map();
  let olderTab = false;
  for (const entry of stuck) {
    for (const id of unsentIds(entry)) {
      if (isOlderTabRow(entry, olderKeys)) olderTab = true;
      else {
        const failure = entry.receipt?.failed?.[id];
        if (failure?.message) reasons.set(id, failure.message);
        else if (!reasons.has(id))
          reasons.set(
            id,
            (!failure && entry.failure?.message) ||
              "This skip did not go through.",
          );
      }
    }
  }
  return {
    message: formatSkipFailureCounts(reasons.values()),
    olderTab,
  };
}

export function retrySkip(entry) {
  if (retries.has(entry.key) || retryRequested(entry)) return false;
  retries.add(entry.key);
  watchSkipConfirmations();
  void retryMutation(entry.key, { asNew: replayExpired(entry.createdAt) })
    .catch(() => {})
    .finally(() => retries.delete(entry.key));
  return true;
}

let stopConfirmed = null;
let refreshTimer = null;
/** Refresh once confirmations arrive and the ready skip queue settles. */
export function watchSkipConfirmations() {
  if (stopConfirmed) return;
  let scope = get(localWorkScope);
  let seen = new Set(Object.keys(get(mutationConfirmations)));
  let dirty = false;
  let partial = new Map();
  const stores = derived(
    [localWorkScope, pendingSkip, mutationOutbox, mutationConfirmations],
    (values) => values,
  );
  const busy = (pending, rows) =>
    pending ||
    rows.some(
      (entry) =>
        isSkip(entry) &&
        (entry.state === "pending" ||
          entry.state === "sending" ||
          (entry.state === "retrying" && entry.nextAt <= Date.now()) ||
          retryRequested(entry)),
    );
  stopConfirmed = stores.subscribe(
    ([activeScope, pending, rows, confirmations]) => {
      clearTimeout(refreshTimer);
      if (activeScope !== scope) {
        scope = activeScope;
        seen = new Set();
        partial.clear();
        dirty = false;
      }
      const checkpoints = new Map();
      for (const entry of rows) {
        if (!isSkip(entry) || (entry.scope && entry.scope !== scope)) continue;
        const count = Object.keys(entry.receipt?.done ?? {}).length;
        if (count > (partial.get(entry.key) ?? 0)) dirty = true;
        if (count) checkpoints.set(entry.key, count);
      }
      partial = checkpoints;
      for (const [target, entry] of Object.entries(confirmations)) {
        if (
          seen.has(target) ||
          (entry?.scope && entry.scope !== scope) ||
          !(isSkip(entry) || target.startsWith(skipTarget("")))
        )
          continue;
        seen.add(target);
        dirty = true;
      }
      if (!dirty || busy(pending, rows)) return;
      refreshTimer = setTimeout(() => {
        if (busy(get(pendingSkip), get(mutationOutbox))) return;
        dirty = false;
        void refreshBrief()?.catch?.(() => {});
      }, 400);
    },
  );
}

export function resetDecideSkip() {
  clearTimeout(timer);
  clearTimeout(refreshTimer);
  timer = null;
  current = null;
  recovered = null;
  retries.clear();
  stopConfirmed?.();
  stopConfirmed = null;
  pendingSkip.set(null);
  skipSaveFailures.set(0);
  stopRecovery?.();
  stopRecovery = null;
  clearTimeout(recoveryTimer);
  recoveryTimer = null;
}
