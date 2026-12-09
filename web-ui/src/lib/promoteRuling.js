/**
 * "Promote to standing ruling": turn one answered ask into a standing
 * ruling (`POST /rulings { ask_ref, kind, answer }`, human only), so later
 * asks with the same title are answered the same way, or (`not_a_decision`)
 * filed as an FYI instead of reaching a person.
 *
 * Two entry points build the same draft: the Inbox timeline (a decision
 * entry and the proposal it answered) and `/decide/preferences?promote=<id>`
 * (an event id: the response event, or the ask itself). Pure.
 */

export const RULING_KINDS = /** @type {const} */ (["answer", "not_a_decision"]);
export const ANSWER_MAX = 2000;

const text = (v) => String(v ?? "").trim();
const eventRef = (id) => {
  const v = text(id);
  return v ? (v.startsWith("event:") ? v : `event:${v}`) : "";
};

/**
 * @typedef {{ askRef: string, question: string, answer: string, kind: "answer" | "not_a_decision" }} PromoteDraft
 */

/**
 * From the Inbox timeline: the decision entry and its proposal (if known).
 * @returns {PromoteDraft | null}
 */
export function draftFromTimeline(decision, proposal = null) {
  const askRef = eventRef(decision?.proposal_event_id || proposal?.id);
  if (!askRef) return null;
  return {
    askRef,
    question: text(proposal?.title),
    answer: text(decision?.chosen_text),
    kind: "answer",
  };
}

/**
 * From `GET /events/{id}` for `?promote=<id>`. A response event names its ask
 * (`request_event_ref`) and carries the answer; an ask event carries the
 * question. `ask` is the ask event when the caller fetched it separately.
 * `answer` is a fallback answer from the URL.
 * @returns {PromoteDraft | null}
 */
export function draftFromEvent(event, { ask = null, answer = "" } = {}) {
  if (!event) return null;
  const payload = event.payload ?? {};
  const requestRef = text(payload.request_event_ref);
  if (requestRef) {
    return {
      askRef: eventRef(requestRef),
      question: text(ask?.payload?.title || ask?.summary),
      answer: text(payload.response_text) || text(answer),
      kind: "answer",
    };
  }
  if (!text(event.id)) return null;
  return {
    askRef: eventRef(event.id),
    question: text(payload.title || event.summary),
    answer: text(answer),
    kind: "answer",
  };
}

/** The ask event a response event answered, or "" for an ask itself. */
export function answeredAskId(event) {
  return text(event?.payload?.request_event_ref).replace(/^event:/, "");
}

/** Why the draft cannot be sent yet, or "". */
export function draftProblem(draft) {
  if (!draft?.askRef) return "This ask can’t be found.";
  if (!RULING_KINDS.includes(draft.kind)) return "Choose what the ruling does.";
  if (draft.kind === "answer" && !text(draft.answer))
    return "Write the answer the ruling gives.";
  if ([...text(draft.answer)].length > ANSWER_MAX)
    return `Keep the answer under ${ANSWER_MAX} characters.`;
  return "";
}

/** The `POST /rulings` body. */
export function rulingRequest(draft, idempotencyKey = "") {
  const body = {
    ask_ref: draft.askRef,
    kind: draft.kind,
    answer: draft.kind === "answer" ? text(draft.answer) : "",
  };
  if (text(idempotencyKey)) body.idempotency_key = text(idempotencyKey);
  return body;
}

/** Plain copy for a failed create. */
export function promoteErrorCopy(error) {
  const status = Number(error?.status ?? error?.coreHttpStatus) || 0;
  const code = text(error?.code ?? error?.coreErrorCode);
  if (code === "idempotency_conflict")
    return "This ruling changed since your last attempt. Review it and save again.";
  if (code === "ask_open" || status === 409)
    return "This ask is still open. Answer it first, then make it a ruling.";
  if (status === 404) return "This ask is no longer visible to you.";
  if (status === 403 || status === 401)
    return "Only a person signed in to this workspace can make a standing ruling.";
  const message = text(error?.message);
  return message && message.length < 200
    ? message
    : "The ruling couldn’t be saved. Try again.";
}

/** Confirmation after the ruling is saved. */
export function promotedCopy(ruling, draft) {
  const q = text(ruling?.question || draft?.question);
  const kind = text(ruling?.kind || draft?.kind);
  if (kind === "not_a_decision")
    return q
      ? `Standing ruling saved: “${q}” is filed as an FYI from now on.`
      : "Standing ruling saved: asks like this are filed as an FYI from now on.";
  return q
    ? `Standing ruling saved: “${q}” is answered the same way from now on.`
    : "Standing ruling saved: asks like this are answered the same way from now on.";
}
