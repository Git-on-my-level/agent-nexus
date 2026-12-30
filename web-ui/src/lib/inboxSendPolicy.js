/**
 * Send policy for the threaded Inbox: how long each journaled send is held
 * for Undo, and the banner each send state shows.
 *
 * A decision (picking a labeled option, confirming a ruling, a Core action,
 * a hand-off, a number-key pick) is one deliberate act, so it leaves at once.
 * Freeform text is held for a short Undo window first. Either way the send is
 * journaled before it leaves and keeps its `request_key` until core confirms.
 *
 * Compose and fork create a thread and send at once from
 * `inboxThreadActions.js`; they never pass through the hold.
 */

export const UNDO_WINDOW_MS = 4000;

/** Hold before dispatch, per journaled action. */
export const SEND_POLICY = Object.freeze({
  decide: Object.freeze({ holdMs: 0 }),
  reply: Object.freeze({ holdMs: UNDO_WINDOW_MS }),
  note: Object.freeze({ holdMs: UNDO_WINDOW_MS }),
});

/** Unknown actions keep the Undo window: holding is the safe default. */
export function holdMsFor(action) {
  return SEND_POLICY[action]?.holdMs ?? UNDO_WINDOW_MS;
}

/**
 * Send states, in order. Undo is offered only while `holding`; from
 * `sending` on, the send cannot be taken back.
 */
export const SEND_STATES = Object.freeze([
  "holding",
  "sending",
  "sent",
  "failed",
]);

/**
 * The banner for a send in `state`.
 * @param {"holding" | "sending" | "sent" | "failed"} state
 * @param {{ key: string, proposalId?: string, text: string, tone?: string, resolve?: boolean, next?: boolean, retry?: any }} context
 */
export function bannerFor(state, context) {
  const { key, text } = context;
  const proposalId = context.proposalId ?? "";
  switch (state) {
    case "holding":
      return { key, proposalId, text, undo: true, fresh: true };
    case "sending":
      return { key, proposalId, text, undo: false, fresh: true };
    case "sent":
      return {
        key,
        proposalId,
        text,
        tone: context.tone ?? "",
        resolve: Boolean(context.resolve),
        next: Boolean(context.next),
        fresh: true,
      };
    case "failed":
      return { key, tone: "warn", text, retry: context.retry };
    default:
      return null;
  }
}
