import { get, writable } from "svelte/store";
import { consumeUploadedAttachments } from "$lib/attachmentWork.js";
import { authenticatedAgent } from "$lib/authSession.js";
import { captureInboxResponseSender } from "$lib/coreClient.js";
import { canUseLocalWorkScope, localWorkScope } from "$lib/localWorkScope.js";
import {
  listLocalWork,
  loadLocalWork,
  loadLocalWorkRecord,
  localWorkEpoch,
  localWorkPrincipal,
  onLocalWorkChanged,
  requestMutationSendLock,
  saveLocalWork,
} from "$lib/localWorkStore.js";
import { mutationFailure } from "$lib/mutationStatus.js";
import {
  expiredReplayError,
  randomUUID,
  replayExpired,
} from "$lib/replayPolicy.js";
import { devActorMode } from "$lib/workspaceContext.js";
import { workspacePath } from "$lib/workspacePaths.js";

const LEGACY_DRAFT_RE = /^inbox:(.+):(reply|context)$/;

/**
 * Compatibility recovery for pre-upgrade Inbox responses (`inbox-send`) and
 * initiative/Decide reply drafts (`inbox:<itemId>:reply|context`) saved on
 * this device before `inboxResponseQueue.js` was retired.
 */
export const legacyInboxWork = writable(/** @type {Array<any>} */ ([]));

let inflight = null;
let requested = false;
const sendingKeys = new Set();

function inboxHref(scope, itemId) {
  try {
    const [org, ws] = JSON.parse(scope);
    if (org && ws && itemId) {
      return workspacePath(org, ws, `/inbox/${encodeURIComponent(itemId)}`);
    }
  } catch {
    /* Fall back to empty href when scope cannot be parsed. */
  }
  return "";
}

function savedResponseText(entry) {
  const req = entry?.request;
  if (typeof req?.response_text === "string" && req.response_text.trim()) {
    return req.response_text;
  }
  if (Array.isArray(req?.answers) && req.answers.length) {
    return req.answers
      .map((answer) =>
        [answer?.ask_ref, answer?.outcome, answer?.response_text]
          .filter(Boolean)
          .join(": "),
      )
      .filter(Boolean)
      .join("\n");
  }
  return String(entry?.message ?? "").trim();
}

function entryTitle(entry, itemId) {
  return (
    String(entry?.item?.title ?? "").trim() ||
    String(entry?.message ?? "").trim() ||
    String(itemId || "Saved Inbox response")
  );
}

function normalizeLegacySend(scope, record) {
  const value = record?.value;
  if (!value || value.state === "superseded") return null;
  const itemId = String(value.itemId ?? "").trim();
  const request =
    value.request && typeof value.request === "object" ? value.request : null;
  if (!itemId || !request) return null;
  const expired = replayExpired(value.createdAt);
  const failure =
    value.failure || (expired ? mutationFailure(expiredReplayError()) : null);
  return {
    kind: "inbox-send",
    key: record.target,
    scope,
    itemId,
    title: entryTitle(value, itemId),
    text: savedResponseText(value),
    request,
    createdAt: value.createdAt || record.updatedAt || 0,
    state: sendingKeys.has(record.target) ? "sending" : "attention",
    expired,
    failure,
    href: inboxHref(scope, itemId),
    raw: value,
  };
}

function normalizeLegacyDraft(scope, record) {
  const match = LEGACY_DRAFT_RE.exec(String(record?.target ?? ""));
  if (!match) return null;
  const text = typeof record.value === "string" ? record.value : "";
  if (!text.trim()) return null;
  const [, itemId, field] = match;
  return {
    kind: "inbox-draft",
    key: record.target,
    scope,
    itemId,
    field,
    title: `Saved ${field === "context" ? "note" : "reply"} draft (${itemId})`,
    text,
    createdAt: record.updatedAt || 0,
    state: "attention",
    href: inboxHref(scope, itemId),
  };
}

export function recoverLegacyInboxWork() {
  if (inflight) {
    requested = true;
    return inflight;
  }
  const run = (async () => {
    try {
      await Promise.resolve();
      do {
        requested = false;
        const scope = get(localWorkScope);
        if (!canUseLocalWorkScope(scope)) {
          legacyInboxWork.set([]);
          break;
        }
        const [sends, drafts] = await Promise.all([
          listLocalWork(scope, "inbox-send"),
          listLocalWork(scope, "draft"),
        ]);
        if (scope !== get(localWorkScope) || !canUseLocalWorkScope(scope)) {
          legacyInboxWork.set([]);
          continue;
        }
        const recoveredSends = sends
          .map((record) => normalizeLegacySend(scope, record))
          .filter(Boolean);
        const sendTexts = new Set(
          recoveredSends.map((entry) => `${entry.itemId}\0${entry.text}`),
        );
        const recoveredDrafts = drafts
          .map((record) => normalizeLegacyDraft(scope, record))
          .filter(
            (entry) =>
              entry && !sendTexts.has(`${entry.itemId}\0${entry.text}`),
          );
        const combined = [...recoveredSends, ...recoveredDrafts].sort(
          (a, b) => a.createdAt - b.createdAt,
        );
        if (scope !== get(localWorkScope) || !canUseLocalWorkScope(scope)) {
          legacyInboxWork.set([]);
          continue;
        }
        legacyInboxWork.set(combined);
      } while (requested);
    } finally {
      if (inflight === run) inflight = null;
    }
  })();
  inflight = run;
  return run;
}

function requestLegacyRecovery() {
  if (!canUseLocalWorkScope(get(localWorkScope))) {
    legacyInboxWork.set([]);
  }
  void recoverLegacyInboxWork();
}

export async function retryLegacyInboxSend(key, { asNew = false } = {}) {
  const scope = get(localWorkScope);
  if (!canUseLocalWorkScope(scope)) return null;
  const epoch = localWorkEpoch(scope);
  const record = await loadLocalWorkRecord(scope, "inbox-send", key);
  if (!record || record.deleted || !record.value) {
    await recoverLegacyInboxWork();
    return null;
  }
  const stored = record.value;
  const itemId = String(stored.itemId ?? "").trim();
  if (!itemId || !stored.request) return null;
  sendingKeys.add(key);
  await recoverLegacyInboxWork();
  try {
    return await requestMutationSendLock(scope, async (lease) => {
      if (epoch !== localWorkEpoch(scope) || scope !== get(localWorkScope)) {
        throw new Error("The submitting identity is no longer active.");
      }
      const latest = await loadLocalWorkRecord(scope, "inbox-send", key);
      if (!latest || latest.deleted || !latest.value) {
        return latest?.deletionReason === "confirmed" ? {} : null;
      }
      const current = latest.value;
      if (current.state === "superseded") return null;
      const expired = replayExpired(current.createdAt);
      if (expired && !asNew) {
        const err = expiredReplayError();
        await saveLocalWork(
          scope,
          "inbox-send",
          key,
          { ...current, state: "attention", failure: mutationFailure(err) },
          { epoch, lease },
        );
        throw err;
      }
      const toSend =
        asNew && expired
          ? {
              ...current,
              createdAt: Date.now(),
              request: { ...current.request, idempotency_key: randomUUID() },
              state: "sending",
              failure: null,
            }
          : { ...current, state: "sending", failure: null };
      // Persist the exact request (including any fresh retry-as-new key) before
      // transmission so an uncertain result reuses the same key on next retry.
      await saveLocalWork(scope, "inbox-send", key, toSend, { epoch, lease });
      const payload = toSend.request;
      const send = captureInboxResponseSender(scope);
      try {
        const result = await send(itemId, payload);
        await saveLocalWork(scope, "inbox-send", key, null, {
          epoch,
          deletionReason: "confirmed",
          lease,
        });
        await consumeUploadedAttachments(
          scope,
          payload.related_refs,
          epoch,
        ).catch(() => {});
        for (const field of ["reply", "context"]) {
          const draftTarget = `inbox:${itemId}:${field}`;
          const draft = await loadLocalWork(scope, "draft", draftTarget);
          if (draft === payload.response_text) {
            await saveLocalWork(scope, "draft", draftTarget, null, { epoch });
          }
        }
        return result;
      } catch (error) {
        if (error?.leaseLost) throw error;
        const failure = mutationFailure(error);
        await saveLocalWork(
          scope,
          "inbox-send",
          key,
          {
            ...toSend,
            attempts: (toSend.attempts || 0) + 1,
            state: "attention",
            failure,
          },
          { epoch, lease },
        ).catch(() => {});
        throw error;
      }
    });
  } finally {
    sendingKeys.delete(key);
    await recoverLegacyInboxWork();
  }
}

export async function discardLegacyInboxWork(entry) {
  const scope = get(localWorkScope);
  if (!entry || !canUseLocalWorkScope(scope) || entry.scope !== scope) return;
  const epoch = localWorkEpoch(scope);
  if (entry.kind === "inbox-send") {
    await requestMutationSendLock(scope, async (lease) => {
      if (epoch !== localWorkEpoch(scope) || scope !== get(localWorkScope)) {
        return;
      }
      await saveLocalWork(scope, "inbox-send", entry.key, null, {
        epoch,
        deletionReason: "discarded",
        lease,
      });
    });
  } else if (entry.kind === "inbox-draft") {
    await saveLocalWork(scope, "draft", entry.key, null, { epoch });
  }
  await recoverLegacyInboxWork();
}

if (typeof window !== "undefined") {
  localWorkScope.subscribe(() => {
    legacyInboxWork.set([]);
    requestLegacyRecovery();
  });
  authenticatedAgent.subscribe(requestLegacyRecovery);
  devActorMode.subscribe(requestLegacyRecovery);
  onLocalWorkChanged(requestLegacyRecovery);
  window.addEventListener("online", requestLegacyRecovery);
  window.addEventListener("focus", requestLegacyRecovery);
  window.addEventListener("anx:local-work-purged", (event) => {
    const scope = get(localWorkScope);
    if (localWorkPrincipal(scope) === event.detail?.principal) {
      legacyInboxWork.set([]);
    }
    requestLegacyRecovery();
  });
}
