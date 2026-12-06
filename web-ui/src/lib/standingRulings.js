/**
 * Standing rulings on Decide: sending an ask back as "not a decision",
 * making an answer always hold, and revoking either.
 *
 * Every write goes through the durable outbox (`mutationOutbox.js`), so a
 * reload or a dropped connection never loses the reader's choice, and a
 * failure shows with a retry instead of a raw error.
 */
import { onInboxResponseCommitted } from "$lib/inboxResponseQueue.js";
import { refreshBrief } from "$lib/briefStore.js";
import {
  enqueueLocalMutation,
  mutationConfirmations,
  mutationOutbox,
} from "$lib/mutationOutbox.js";
import { needsRulingReview } from "$lib/rulingConfirmation.js";
import { randomUUID } from "$lib/replayPolicy.js";
import {
  NOT_A_DECISION,
  RULING_CONFIRM,
  RULING_CREATE,
  RULING_REVOKE,
} from "$lib/standingRulingSend.js";

/** The public reason an asker reads when its ask is sent back. */
export const NOT_A_DECISION_REASON =
  "Not a decision: this is information, not a choice. Use anx tell for it.";

export const STANDING_OPERATIONS = [
  NOT_A_DECISION,
  RULING_CONFIRM,
  RULING_CREATE,
  RULING_REVOKE,
];

export const notADecisionTarget = (itemId) => `not-a-decision:${itemId}`;
const rulingTarget = (askRef) => `ruling:${askRef}`;
export const revokeTarget = (id) => `ruling-revoke:${id}`;

/**
 * A single ask or review backed by an ask event can be sent back or ruled
 * on. A batch, an access or host request and a PM proposal cannot: each has
 * its own way to be answered.
 */
export function canRuleOn(decision) {
  return (
    (decision?.kind === "ask" || decision?.kind === "review") &&
    Boolean(decision.eventRef) &&
    !decision.batch &&
    !decision.accessRequestId
  );
}

/** Send an ask back as not a decision; `always` also records a ruling. */
export function enqueueNotADecision({ itemId, askRef, always, title, href }) {
  const key = randomUUID();
  return enqueueLocalMutation({
    key,
    target: notADecisionTarget(itemId),
    operation: NOT_A_DECISION,
    href,
    title: "Send back: not a decision",
    preview: title,
    request: {
      ask_ref: askRef,
      always: Boolean(always),
      body: {
        request_key: key,
        reason: NOT_A_DECISION_REASON,
        evidence: [askRef],
      },
    },
  });
}

/** Make an answer that was sent a standing ruling for its question. */
function enqueueStandingAnswer({ askRef, answer, title, href }) {
  return enqueueLocalMutation({
    key: randomUUID(),
    target: rulingTarget(askRef),
    operation: RULING_CREATE,
    href,
    title: "Always answer this way",
    preview: title ? `${title} → ${answer}` : answer,
    request: { body: { ask_ref: askRef, kind: "answer", answer } },
  });
}

export const confirmRulingTarget = (id) => `ruling-confirm:${id}`;
/** Turning a confirmed shadow matcher on is its own, second action. */
export const liveRulingTarget = (id) => `ruling-live:${id}`;

/**
 * `mode` selects how a matcher starts. Promoting an existing shadow ruling
 * uses its own outbox target so it remains distinct from proposal confirmation.
 */
export function enqueueRulingConfirm({
  id,
  question,
  href,
  contentDigest,
  mode = "",
  promote = false,
}) {
  const key = randomUUID();
  return enqueueLocalMutation({
    key,
    target: promote ? liveRulingTarget(id) : confirmRulingTarget(id),
    operation: RULING_CONFIRM,
    href,
    title: promote ? "Turn ruling on" : "Confirm ruling",
    preview: question,
    request: {
      id,
      body: {
        idempotency_key: key,
        ...(mode ? { mode } : {}),
        ...(contentDigest
          ? {
              expected_content_digest: contentDigest,
              expected_status: promote ? "active" : "proposed",
            }
          : {}),
      },
    },
  });
}

export function enqueueRulingRevoke({ id, question, href }) {
  return enqueueLocalMutation({
    key: randomUUID(),
    target: revokeTarget(id),
    operation: RULING_REVOKE,
    href,
    title: "Revoke standing ruling",
    preview: question,
    request: { id },
  });
}

/*
 * "Always answer this way" waits for the answer itself. An answer sits behind
 * the undo window first; a ruling made then would outlive an answer the
 * reader took back. So the intent is held here per item and turned into a
 * ruling only when the queue reports that answer committed. Each new answer
 * to the same item replaces the intent (or clears it), so an undone answer
 * followed by an unticked one makes no ruling.
 */
const intents = new Map();

function setStandingAnswerIntent(itemId, intent) {
  if (intent?.askRef && intent.answer) intents.set(itemId, intent);
  else intents.delete(itemId);
}

/**
 * Called on every answer to `itemId`: records the intent when the reader
 * ticked "Always answer this way" on a decision that can be ruled on, and
 * clears any earlier intent otherwise.
 */
export function intend(itemId, wanted, decision, answer) {
  setStandingAnswerIntent(
    itemId,
    wanted && canRuleOn(decision)
      ? { askRef: decision.eventRef, answer, title: decision.title }
      : null,
  );
}

export function standingAnswerIntent(itemId) {
  return intents.get(itemId) ?? null;
}

/**
 * Item ids of asks the reader sent back: waiting to send, sending, or
 * confirmed. Decide drops those rows at once, the way an answered row
 * leaves; a send that needs the reader (`attention`) brings the row back
 * with its retry.
 */
export function sentBackItemIds(outbox, confirmations) {
  const prefix = notADecisionTarget("");
  return [
    ...(outbox ?? [])
      .filter(
        (entry) =>
          entry.operation === NOT_A_DECISION && entry.state !== "attention",
      )
      .map((entry) => entry.target),
    ...Object.keys(confirmations ?? {}),
  ]
    .filter((target) => String(target ?? "").startsWith(prefix))
    .map((target) => target.slice(prefix.length));
}

let stopListening = null;
/** Idempotent. Called by the decision card, so any page that can answer listens. */
export function watchStandingAnswers() {
  if (stopListening) return;
  const stopCommitted = onInboxResponseCommitted((itemId) => {
    const intent = intents.get(itemId);
    if (!intent) return;
    intents.delete(itemId);
    // A failure here is the outbox's to show; the answer itself is sent.
    void enqueueStandingAnswer(intent).catch(() => {});
  });
  // Once core confirms an ask went back, read the brief again so the row is
  // gone because core says so, not only because this tab hid it.
  const seen = new Set();
  const prefix = notADecisionTarget("");
  const stopConfirmed = mutationConfirmations.subscribe((rows) => {
    for (const [target, entry] of Object.entries(rows ?? {})) {
      const key = entry.key || target;
      if (
        (!target.startsWith(prefix) &&
          !target.startsWith(confirmRulingTarget("")) &&
          !target.startsWith(liveRulingTarget("")) &&
          !target.startsWith(revokeTarget(""))) ||
        seen.has(key)
      )
        continue;
      seen.add(key);
      const revokedRuling =
        entry.operation === RULING_REVOKE ? entry.result?.ruling : undefined;
      void refreshBrief({ revokedRuling })?.catch?.(() => {});
    }
  });
  const reviewed = new Set();
  const stopReview = mutationOutbox.subscribe((rows) => {
    for (const entry of rows) {
      if (!needsRulingReview(entry) || reviewed.has(entry.key)) continue;
      reviewed.add(entry.key);
      void refreshBrief()?.catch?.(() => {});
    }
  });
  stopListening = () => {
    stopCommitted();
    stopConfirmed();
    stopReview();
  };
}

export function resetStandingAnswers() {
  intents.clear();
  stopListening?.();
  stopListening = null;
}
