import { canUseLocalWorkScope } from "$lib/localWorkScope.js";
import {
  loadLocalWork,
  localWorkEpoch,
  saveLocalWork,
} from "$lib/localWorkStore.js";
import { RULING_KINDS, rulingRequest } from "$lib/promoteRuling.js";

/**
 * Device-only draft and idempotency-key persistence for standing-ruling
 * promotion forms (`PromoteRulingModal` and `PromoteRulingPanel`).
 *
 * Edits are checkpointed locally under `(workspace, principal, askRef)`.
 * Before `POST /rulings`, the submitted snapshot and its `idempotency_key`
 * are saved so an ambiguous network failure reuses the same key across
 * retries or reloads without revoking a newer ruling from another human.
 * Confirmed cleanup clears the draft only when the stored snapshot still
 * matches what was confirmed.
 */

export function promoteDraftTarget(askRef) {
  const ref = String(askRef ?? "").trim();
  return ref ? `ruling:promote:${ref}` : "";
}

export function promoteBodyKey(draft) {
  return JSON.stringify(rulingRequest(draft));
}

export function newPromoteIdempotencyKey() {
  if (
    typeof crypto !== "undefined" &&
    typeof crypto.randomUUID === "function"
  ) {
    return `promote-${crypto.randomUUID()}`;
  }
  return `promote-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

/**
 * Build the plain JSON snapshot persisted to device storage.
 * @param {import("$lib/promoteRuling.js").PromoteDraft} draft
 * @param {{ idempotencyKey?: string, bodyKey?: string }} [pending]
 */
export function promoteSnapshot(
  draft,
  { idempotencyKey = "", bodyKey = "" } = {},
) {
  const body = promoteBodyKey(draft);
  const keepKey = Boolean(idempotencyKey && bodyKey === body);
  return {
    kind: draft.kind,
    answer: String(draft.answer ?? ""),
    idempotency_key: keepKey ? idempotencyKey : "",
    body_key: keepKey ? bodyKey : "",
  };
}

/**
 * Pick the idempotency key for the next submit attempt: reuse the stored key
 * when the body has not changed since the last attempt; mint a fresh key
 * whenever the user edited kind or answer.
 */
export function nextPromoteKey(draft, pendingKey = "", pendingBody = "") {
  const body = promoteBodyKey(draft);
  if (pendingKey && pendingBody === body) {
    return { key: pendingKey, bodyKey: body };
  }
  return { key: newPromoteIdempotencyKey(), bodyKey: body };
}

/** Apply a restored device snapshot onto an initial promote draft. */
export function applyRestoredPromoteDraft(base, saved) {
  if (!saved || typeof saved !== "object") {
    return { draft: { ...base }, idempotencyKey: "", bodyKey: "" };
  }
  const kind = RULING_KINDS.includes(saved.kind) ? saved.kind : base.kind;
  const answer = typeof saved.answer === "string" ? saved.answer : base.answer;
  const draft = { ...base, kind, answer };
  const body = promoteBodyKey(draft);
  const keepKey =
    typeof saved.idempotency_key === "string" &&
    saved.idempotency_key &&
    saved.body_key === body;
  return {
    draft,
    idempotencyKey: keepKey ? saved.idempotency_key : "",
    bodyKey: keepKey ? saved.body_key : "",
  };
}

export async function loadPromoteDraft(scope, askRef) {
  const target = promoteDraftTarget(askRef);
  if (!target || !scope || !canUseLocalWorkScope(scope)) return null;
  try {
    return await loadLocalWork(scope, "draft", target);
  } catch {
    return null;
  }
}

export async function savePromoteDraft(
  scope,
  askRef,
  snapshot,
  epoch,
  { required = false } = {},
) {
  const target = promoteDraftTarget(askRef);
  if (!target || !scope || !canUseLocalWorkScope(scope)) {
    if (required) {
      throw new Error(
        "Sign in before saving a standing ruling so your draft can be saved to device storage.",
      );
    }
    return false;
  }
  try {
    await saveLocalWork(scope, "draft", target, snapshot, { epoch });
    return true;
  } catch {
    if (required) {
      throw new Error(
        "Your standing ruling couldn’t be saved to device storage before sending. Check browser storage and try again.",
      );
    }
    return false;
  }
}

export async function clearConfirmedPromoteDraft(
  scope,
  askRef,
  submitted,
  epoch,
) {
  const target = promoteDraftTarget(askRef);
  if (!target || !scope || !canUseLocalWorkScope(scope)) return false;
  try {
    if (epoch !== undefined && localWorkEpoch(scope) !== epoch) return false;
    const latest = await loadLocalWork(scope, "draft", target);
    if (latest !== null && JSON.stringify(latest) !== JSON.stringify(submitted))
      return false;
    await saveLocalWork(scope, "draft", target, null, {
      epoch,
      deletionReason: "confirmed",
    });
    return true;
  } catch {
    return false;
  }
}

/**
 * Freeze one ruling-promotion submit. The complete wire body and its
 * idempotency key are fixed here, synchronously, from a private copy of the
 * draft, so a later edit to the bound form can never change what is
 * journaled, sent, retried or cleared under this key.
 *
 * @param {import("$lib/promoteRuling.js").PromoteDraft} draft
 * @param {string} [pendingKey]
 * @param {string} [pendingBody]
 */
export function freezePromoteSubmission(
  draft,
  pendingKey = "",
  pendingBody = "",
) {
  const copy = Object.freeze({
    askRef: String(draft?.askRef ?? ""),
    question: String(draft?.question ?? ""),
    kind: draft?.kind,
    answer: String(draft?.answer ?? ""),
  });
  const { key, bodyKey } = nextPromoteKey(copy, pendingKey, pendingBody);
  const wire = JSON.stringify(rulingRequest(copy, key));
  const record = Object.freeze(
    promoteSnapshot(copy, { idempotencyKey: key, bodyKey }),
  );
  return Object.freeze({
    askRef: copy.askRef,
    draft: copy,
    key,
    bodyKey,
    wire,
    record,
  });
}

/**
 * Persist, send and confirm one frozen submit. Everything the caller can
 * observe (journal record, outbound body, confirmation cleanup) derives from
 * `freezePromoteSubmission`, which runs before the first `await`.
 * `submission` is available synchronously so the caller can adopt its key
 * before any await. An edit made while this runs stays a separate keyless
 * draft: `checkpoint` saves it with the old key only if the body matches.
 *
 * @param {{
 *   scope: string,
 *   epoch?: number,
 *   draft: import("$lib/promoteRuling.js").PromoteDraft,
 *   pendingKey?: string,
 *   pendingBody?: string,
 *   send: (body: any) => Promise<any>,
 *   alive?: () => boolean,
 *   persist?: typeof savePromoteDraft,
 *   clear?: typeof clearConfirmedPromoteDraft,
 * }} options
 */
export function startPromoteSubmission({
  scope,
  epoch = localWorkEpoch(scope),
  draft,
  pendingKey = "",
  pendingBody = "",
  send,
  alive = () => true,
  persist = savePromoteDraft,
  clear = clearConfirmedPromoteDraft,
}) {
  const submission = freezePromoteSubmission(draft, pendingKey, pendingBody);
  // Called synchronously: the journal write lands before this returns.
  const saved = persist(scope, submission.askRef, submission.record, epoch, {
    required: true,
  });
  const done = (async () => {
    await saved;
    if (!alive()) return { submission, result: undefined, aborted: true };
    // A fresh parse per attempt: the transport gets its own object, and the
    // bytes are exactly the frozen wire body.
    const result = await send(JSON.parse(submission.wire));
    await clear(scope, submission.askRef, submission.record, epoch);
    return { submission, result, aborted: false };
  })();
  return { submission, done };
}
