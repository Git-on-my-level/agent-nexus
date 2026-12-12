import {
  draftProblem,
  promoteErrorCopy,
  promotedCopy,
} from "$lib/promoteRuling.js";
import {
  promoteSnapshot,
  savePromoteDraft,
  startPromoteSubmission,
} from "$lib/promoteRulingDraft.js";
import { localWorkEpoch } from "$lib/localWorkStore.js";

/**
 * The one submit path for standing-ruling promotion, shared by the Inbox
 * modal (`PromoteRulingModal`) and the Decide panel (`PromoteRulingPanel`).
 *
 * `submitPromoteRuling` validates, then calls `startPromoteSubmission`
 * synchronously: the wire body, the idempotency key and the device journal
 * record are frozen from a private copy of the draft before the first
 * `await`, so an edit made while the request is in flight never changes
 * what is sent, retried or cleared under that key. The caller adopts
 * `key`/`bodyKey` at once and awaits `outcome`, which never rejects.
 *
 * `checkpointPromoteDraft` is the matching autosave for every edit.
 *
 * `promotePreview` and `supersededRuling` make the frozen preview
 * scannable: exact scope, a plain-English summary of what the rule will do,
 * and which standing ruling (if any) it replaces.
 */

/**
 * @typedef {{ status: "saved", ruling: any, message: string }
 *   | { status: "failed", message: string }
 *   | { status: "aborted" }} PromoteOutcome
 */

/**
 * @param {{
 *   scope: string,
 *   draft: import("$lib/promoteRuling.js").PromoteDraft,
 *   pendingKey?: string,
 *   pendingBody?: string,
 *   send?: ((body: any) => Promise<any>) | null,
 *   alive?: () => boolean,
 *   epoch?: number,
 *   persist?: Function,
 *   clear?: Function,
 * }} options
 * @returns {{ problem: string } | { problem: "", key: string, bodyKey: string, submission: any, outcome: Promise<PromoteOutcome> }}
 */
export function submitPromoteRuling({
  scope,
  draft,
  pendingKey = "",
  pendingBody = "",
  send,
  alive = () => true,
  epoch,
  persist,
  clear,
}) {
  const problem = draftProblem(draft);
  if (problem) return { problem };
  if (typeof send !== "function")
    return { problem: "This workspace can’t save rulings from here." };
  // Synchronous: freezes body, key and journal record before any await.
  const { submission, done } = startPromoteSubmission({
    scope,
    epoch: epoch ?? localWorkEpoch(scope),
    draft,
    pendingKey,
    pendingBody,
    send,
    alive,
    ...(persist ? { persist } : {}),
    ...(clear ? { clear } : {}),
  });
  /** @type {Promise<PromoteOutcome>} */
  const outcome = done.then(
    ({ result, aborted }) =>
      aborted || !alive()
        ? { status: "aborted" }
        : {
            status: "saved",
            ruling: result?.ruling ?? null,
            message: promotedCopy(result?.ruling, submission.draft),
          },
    (error) =>
      alive()
        ? { status: "failed", message: promoteErrorCopy(error) }
        : { status: "aborted" },
  );
  return {
    problem: "",
    key: submission.key,
    bodyKey: submission.bodyKey,
    submission,
    outcome,
  };
}

/** Autosave one edit, keeping the pending key only while the body matches. */
export function checkpointPromoteDraft(
  scope,
  draft,
  { pendingKey = "", pendingBody = "" } = {},
  save = savePromoteDraft,
) {
  if (!draft) return Promise.resolve(false);
  const snap = promoteSnapshot(draft, {
    idempotencyKey: pendingKey,
    bodyKey: pendingBody,
  });
  return save(scope, draft.askRef, snap, localWorkEpoch(scope));
}

const text = (v) => String(v ?? "").trim();
const bareActor = (v) => text(v).replace(/^actor:/, "");
/** Core's `title_key`: the ask title, trimmed and lower-cased. */
const titleKey = (v) => text(v).toLowerCase();

/** `GET /rulings` returns at most this many rulings per page. */
export const RULINGS_PAGE_LIMIT = 200;

/**
 * The active standing ruling Core would revoke when this draft is saved, or
 * null. Core replaces only a ruling with the same title key, the same kind
 * and the same requester (`requester` is empty for `answer`, the asking
 * actor for `not_a_decision`), so a `not_a_decision` promotion never
 * supersedes an `answer` ruling and vice versa.
 *
 * @param {any[]} rulings `GET /rulings` rows
 * @param {import("$lib/promoteRuling.js").PromoteDraft} draft
 * @param {{ requesterId?: string }} [ctx] the asking actor (`not_a_decision`)
 */
export function supersededRuling(rulings, draft, { requesterId = "" } = {}) {
  const key = titleKey(draft?.question);
  const kind = draft?.kind;
  if (!key || !kind) return null;
  const requester = kind === "not_a_decision" ? bareActor(requesterId) : "";
  const matches = (Array.isArray(rulings) ? rulings : []).filter((r) => {
    if (!isLiveRuling(r)) return false;
    const m = rulingMatchKey(r);
    return (
      m !== null &&
      m.kind === kind &&
      m.titleKey === key &&
      m.requester === requester
    );
  });
  if (!matches.length) return null;
  return matches.reduce((a, b) =>
    Date.parse(b.created_at ?? "") > Date.parse(a.created_at ?? "") ? b : a,
  );
}

/**
 * The replacement key of one `GET /rulings` row, or null for a row that is
 * not a standing ruling (an operating ruling without `match`).
 *
 * `GET /rulings` serves `OperatingRuling.JSON()`: every row has top-level
 * `kind: "operating"`, and a standing ruling carries its key under `match`
 * (`match.kind`, `match.title` = Core's `title_key`, `match.requester`).
 * A flat row (`kind: "answer" | "not_a_decision"`, `question`,
 * `requester`, the `StandingRuling` shape) is still read for older cores.
 * @returns {{ kind: string, titleKey: string, requester: string } | null}
 */
export function rulingMatchKey(r) {
  if (!r || typeof r !== "object") return null;
  if (r.match && typeof r.match === "object") {
    const kind = text(r.match.kind);
    const key = titleKey(r.match.title);
    return kind && key
      ? { kind, titleKey: key, requester: bareActor(r.match.requester) }
      : null;
  }
  if (r.kind === "answer" || r.kind === "not_a_decision")
    return {
      kind: r.kind,
      titleKey: titleKey(r.question),
      requester: bareActor(r.requester),
    };
  return null;
}

/** Active and not revoked, per the wire's `status`, `active` and `revoked_at`. */
function isLiveRuling(r) {
  if (!r || r.active === false || text(r.revoked_at)) return false;
  const status = text(r.status);
  return !status || status === "active";
}

const quote = (v, max = 140) => {
  const s = text(v);
  return s.length > max ? `${s.slice(0, max - 1)}…` : s;
};

/**
 * What the preview shows above the Save button.
 * @param {import("$lib/promoteRuling.js").PromoteDraft} draft
 * @param {{ workspace?: string, requester?: string, existing?: any }} [ctx]
 * @returns {{ scope: { label: string, value: string }[], summary: string, supersedes: { text: string, ref: string } | null }}
 */
export function promotePreview(
  draft,
  { workspace = "", requester = "", existing = null } = {},
) {
  const question = quote(draft?.question) || "this question";
  const notDecision = draft?.kind === "not_a_decision";
  const scope = [
    { label: "Workspace", value: text(workspace) || "This workspace" },
    {
      label: "Applies to",
      value: notDecision
        ? text(requester) || "The agent that asked"
        : "Any agent that asks",
    },
  ];
  const summary = notDecision
    ? `When ${text(requester) || "this agent"} asks “${question}” again, it is filed as an FYI instead of reaching you.`
    : text(draft?.answer)
      ? `When an agent asks “${question}”, it gets “${quote(draft.answer)}” without asking you.`
      : `When an agent asks “${question}”, it gets your answer without asking you.`;
  const supersedes = existing
    ? {
        ref: text(existing.ref || existing.id),
        text:
          rulingMatchKey(existing)?.kind === "not_a_decision"
            ? "Replaces the standing ruling that files this as an FYI."
            : `Replaces the standing ruling that answers “${quote(existing.answer, 80)}”.`,
      }
    : null;
  return { scope, summary, supersedes };
}

/**
 * @typedef {{ status: "loading" }
 *   | { status: "found", ruling: any }
 *   | { status: "none" }
 *   | { status: "partial" }
 *   | { status: "unavailable" }} SupersedeCheck
 */

const MAX_RULING_PAGES = 10;

/**
 * Look for the standing ruling this draft replaces, following
 * `next_cursor`. Never claims "none" without having seen every candidate:
 * - "unavailable": no list method, a failed read, or a `not_a_decision`
 *   draft whose requester is unknown (Core keys it by requester);
 * - "partial": a full page (the API cap) with no cursor to continue, or
 *   the page budget ran out, and no match among what was read.
 * @returns {Promise<SupersedeCheck>}
 */
export async function loadSupersededRuling(
  client,
  draft,
  { requesterId = "", signal } = {},
) {
  if (typeof client?.listStandingRulings !== "function")
    return { status: "unavailable" };
  if (draft?.kind === "not_a_decision" && !bareActor(requesterId))
    return { status: "unavailable" };
  try {
    let after = "";
    for (let page = 0; page < MAX_RULING_PAGES; page++) {
      const result = await client.listStandingRulings({
        ...(after ? { after } : {}),
        ...(signal ? { signal } : {}),
      });
      const rows = Array.isArray(result?.rulings) ? result.rulings : [];
      const ruling = supersededRuling(rows, draft, { requesterId });
      if (ruling) return { status: "found", ruling };
      after = text(result?.next_cursor);
      if (!after)
        return rows.length >= RULINGS_PAGE_LIMIT
          ? { status: "partial" }
          : { status: "none" };
    }
    return { status: "partial" };
  } catch {
    return { status: "unavailable" };
  }
}
