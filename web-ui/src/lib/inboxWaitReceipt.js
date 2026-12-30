import { shortHost } from "$lib/agentIdentity.js";
import { duration, waitState } from "$lib/inboxThreadModel.js";
import { formatAbsoluteDateTime } from "$lib/time/format.js";

/**
 * The lifecycle receipt for a Waiting thread: one short pill that says
 * where the reader's message is, plus the exact moment that was last
 * observed. It is a calm reading of `waitState` (which owns the honest
 * delivery rules): ordinary progress (Queued, Delivered, Working, busy
 * elsewhere, status unknown) is neutral; only a state that needs a person
 * (Stalled, Failed, Action needed) carries warning or danger tone.
 *
 * `run` is set only for a verified active run: a run core attributes to
 * this thread's wake (claimed, or with a `stale_at`). A run the owner is
 * doing for something else is never linked as this thread's work.
 */

/** @typedef {"queued"|"delivered"|"working"|"elsewhere"|"unavailable"|"action"|"picked_up"|"sent"|"idle"|"stalled"|"failed"} ReceiptKind */

const text = (v) => String(v ?? "").trim();
const ms = (iso) => {
  const t = Date.parse(text(iso));
  return Number.isFinite(t) ? t : NaN;
};

/** Tone per kind. Only states that need a person are not neutral. */
export const RECEIPT_TONES = Object.freeze({
  queued: "",
  delivered: "",
  picked_up: "",
  sent: "",
  working: "ok",
  elsewhere: "",
  unavailable: "",
  idle: "",
  stalled: "warn",
  action: "danger",
  failed: "danger",
});

function kindOf(wait, thread) {
  const delivery = thread?.delivery ?? {};
  const state = text(delivery.state);
  if (wait.followUp) return wait.followUp;
  if (wait.elsewhere) return "elsewhere";
  if (wait.unavailable) return "unavailable";
  if (wait.waking) return "queued";
  if (wait.dot === "is-live") return "working";
  if (wait.saved)
    return wait.code === "runtime_auth_failed" ||
      wait.code === "runtime_config_failed"
      ? "action"
      : "failed";
  if (wait.retry === "Retry" || (wait.noRetry && wait.tone === "danger"))
    return "stalled";
  if (wait.retry === "Nudge" || (wait.noRetry && wait.tone === "warn"))
    return "idle";
  if (state === "offline" || thread?.owner_agent?.wake_state === "offline")
    return "action";
  if (state === "queued") return "queued";
  return "delivered";
}

/**
 * The newest instant core reported for this delivery itself, as an ISO
 * string: when the wake started or finished. A bridge check-in or the
 * reader's own reply is not an observation of the delivery, so neither is
 * ever shown as "seen".
 */
function observedIso(thread) {
  const delivery = thread?.delivery ?? {};
  const candidates = [
    delivery.finished_at,
    delivery.started_at,
    thread?.follow_up_picked_up_at,
  ]
    .map((iso) => ({ iso: text(iso), t: ms(iso) }))
    .filter((c) => Number.isFinite(c.t));
  if (!candidates.length) return "";
  return candidates.reduce((a, b) => (b.t > a.t ? b : a)).iso;
}

/** Exact local timestamp for a title or detail line. */
export function exactStamp(iso) {
  return Number.isFinite(ms(iso)) ? formatAbsoluteDateTime(iso) : "";
}

/**
 * The active run linked to this thread's wake, or null.
 * @returns {{ runId: string, agentId: string } | null}
 */
export function activeRunLink(thread, now = Date.now()) {
  const wait = waitState(thread, now);
  if (wait.dot !== "is-live" || wait.waking) return null;
  const delivery = thread?.delivery ?? {};
  const owner = thread?.owner_agent ?? {};
  const runId = text(delivery.run_id) || text(owner.active_run?.id);
  const agentId = text(delivery.target_actor_id) || text(owner.id);
  return runId && agentId ? { runId, agentId } : null;
}

/**
 * @param {any} thread a Waiting thread row
 * @param {number} [now]
 * @returns {{ kind: ReceiptKind, label: string, tone: string, detail: string, observedAt: string, observed: string, title: string, run: { runId: string, agentId: string } | null }}
 */
export function waitReceipt(thread, now = Date.now()) {
  const wait = waitState(thread, now);
  const kind = kindOf(wait, thread);
  const delivery = thread?.delivery ?? {};
  const host = shortHost(
    text(delivery.target_host || thread?.owner_agent?.host),
    thread?.owner_agent?.host_display,
  );
  const label = {
    queued: "Queued",
    delivered: "Delivered",
    picked_up: "Picked up",
    sent: "Not picked up yet",
    working: `Working · ${duration(now - (wait.since || now))}`,
    elsewhere: "Agent busy elsewhere",
    unavailable: "Status unavailable",
    action: host ? `Action needed on ${host}` : "Action needed",
    idle: "Idle",
    stalled: "Stalled",
    failed: "Failed",
  }[kind];
  const observedAt = observedIso(thread);
  const observed = exactStamp(observedAt);
  const detail = wait.reason || wait.head;
  return {
    kind,
    label,
    tone: RECEIPT_TONES[kind],
    detail,
    observedAt,
    observed,
    title: observed
      ? `${detail} · last observed ${observed}`
      : `${detail} · not observed yet`,
    run: kind === "working" ? activeRunLink(thread, now) : null,
  };
}
