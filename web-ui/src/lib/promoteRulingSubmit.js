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
const norm = (v) => text(v).toLowerCase().replace(/\s+/g, " ");

/**
 * The active standing ruling this draft would replace: the newest active
 * ruling for the same ask, or for the same question title.
 * @param {any[]} rulings `GET /rulings` page
 * @param {import("$lib/promoteRuling.js").PromoteDraft} draft
 */
export function supersededRuling(rulings, draft) {
  const q = norm(draft?.question);
  const ask = text(draft?.askRef);
  const matches = (Array.isArray(rulings) ? rulings : []).filter(
    (r) =>
      r &&
      r.active !== false &&
      !r.revoked_at &&
      r.kind !== "operating" &&
      ((ask && text(r.source_ask_ref) === ask) ||
        (q && norm(r.question || r.match?.title) === q)),
  );
  if (!matches.length) return null;
  return matches.reduce((a, b) =>
    Date.parse(b.created_at ?? "") > Date.parse(a.created_at ?? "") ? b : a,
  );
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
          existing.kind === "not_a_decision"
            ? "Replaces the standing ruling that files this as an FYI."
            : `Replaces the standing ruling that answers “${quote(existing.answer, 80)}”.`,
      }
    : null;
  return { scope, summary, supersedes };
}

/**
 * Read the first page of standing rulings and find the one this draft
 * replaces. `null` when none does; `undefined` when it cannot be checked
 * (no list method, or the read failed), so the preview never claims
 * "nothing to replace" without having looked.
 */
export async function loadSupersededRuling(client, draft) {
  if (typeof client?.listStandingRulings !== "function") return undefined;
  try {
    const page = await client.listStandingRulings({});
    return supersededRuling(page?.rulings, draft);
  } catch {
    return undefined;
  }
}
