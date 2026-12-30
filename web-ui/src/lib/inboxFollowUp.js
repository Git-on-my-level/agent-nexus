/**
 * The two clocks on a Desk follow-up: a reply the agent has 15 minutes to
 * pick up, and the reader's return-if-no-reply timer. Core decides when a
 * thread comes back (`overdue_reason`); this only words it. Pure, and free
 * of other Inbox imports so the thread model can use it.
 */

const MIN = 60_000;

/** Core stamps `follow_up_pickup_due_at` this long after the reply. */
const PICKUP_WINDOW_MS = 15 * MIN;

/** Return-if-no-reply choices, in seconds. */
export const RETURN_AFTER_OPTIONS = Object.freeze([
  Object.freeze({ seconds: 3_600, label: "1h" }),
  Object.freeze({ seconds: 14_400, label: "4h" }),
  Object.freeze({ seconds: 86_400, label: "24h" }),
]);
export const DEFAULT_RETURN_AFTER = 14_400;

function span(msValue) {
  const m = Math.round(msValue / MIN);
  if (m < 60) return `${m}m`;
  return m % 60 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${m / 60}h`;
}

/**
 * Why a follow-up came back to the Inbox unanswered, or null.
 * @returns {{ reason: "not_picked_up" | "no_answer", text: string } | null}
 */
export function overdueCue(thread) {
  if (thread?.mailbox !== "inbox") return null;
  if (thread.overdue_reason === "not_picked_up")
    return {
      reason: "not_picked_up",
      text: `Not picked up in ${span(PICKUP_WINDOW_MS)}`,
    };
  if (thread.overdue_reason !== "no_answer") return null;
  const waited =
    Date.parse(thread.follow_up_due_at) -
    (Date.parse(thread.follow_up_pickup_due_at) - PICKUP_WINDOW_MS);
  const within = waited > 0 ? ` in ${span(waited)}` : "";
  return {
    reason: "no_answer",
    // A timer shorter than the pickup window can end before any pickup.
    text: thread.follow_up_picked_up_at
      ? `Picked up, no answer${within}`
      : `No answer${within}`,
  };
}

/** Whether a waiting follow-up was picked up; null when core keeps no clock. */
export function followUpState(thread) {
  if (thread?.follow_up_picked_up_at) return "picked_up";
  return thread?.follow_up_pickup_due_at ? "sent" : null;
}
