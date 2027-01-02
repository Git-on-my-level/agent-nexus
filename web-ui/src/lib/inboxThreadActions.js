/**
 * Writes for the threaded Inbox. Rules from the product charter:
 *
 * - Reply and Pick never auto-advance. The thread stays on screen and a
 *   banner confirms in place, naming the mailbox core returned, with Mark
 *   resolved and Next. A row that moved stays in the list, marked, until the
 *   reader moves on. A move is shown early only where the contract
 *   guarantees it (`inboxDestination.js`).
 * - Reply, Pick, Compose and Fork are written to the send journal before
 *   they leave and sent with their original `request_key` until core
 *   answers. A reply is held for a short Undo window first; a pick is an
 *   explicit decision and leaves at once (`inboxSendPolicy.js`).
 * - Resolve, Snooze, Reopen and Reroute apply at once; Undo sends the inverse.
 */
import {
  agentName,
  mentionedAgentIds,
  nextRowKey,
  rowKey,
  splitRowKey,
} from "./inboxThreadModel.js";
import {
  HANDOFF_ACTION,
  coreActionCopy,
  decideBody,
  decisionOptions,
  isCoreAction,
} from "./inboxDecisionModel.js";
import { checklistBody, verdictCounts, verdictDraftKey } from "./inboxChecklist.js";
import {
  decideDestination,
  movedCopy,
  replyDestination,
  sentCopy,
} from "./inboxDestination.js";
import { isDeskWorkspace } from "./inboxSources.js";
import { setNoteMode } from "./composerMode.svelte.js";
import { compactHostLabels } from "./agentIdentity.js";
import { delay, newRequestKey, sendWithRetry } from "./inboxThreadSend.js";
import { autoRetryMaxAgeMs } from "./replayPolicy.js";

import { createInboxTransitions } from "./inboxTransitions.js";
import { UNDO_WINDOW_MS, bannerFor, holdMsFor } from "./inboxSendPolicy.js";

export { UNDO_WINDOW_MS };

/** @param {import("./inboxThreadsStore.svelte.js").InboxThreadsStore} store */
export function createInboxActions(store) {
  /** key -> AbortController for a held send */
  const holds = new Map();
  /**
   * request_key of a POST this store has started and not finished. The store
   * survives leaving Inbox, and a decision never enters `holds` (its journal
   * `holdUntil` is already due), so `recover` on the next mount would send
   * that same key again while this POST is still outstanding.
   */
  const sendingKeys = new Set();

  const scopeOf = (workspaceKey) => store.workspace(workspaceKey)?.scope ?? "";

  function setPending(key, list) {
    const next = { ...store.pending };
    if (list.length) next[key] = list;
    else delete next[key];
    store.pending = next;
  }
  const updatePending = (key, id, patch) =>
    setPending(
      key,
      (store.pending[key] ?? []).map((p) =>
        p.id === id ? { ...p, ...patch } : p,
      ),
    );
  const dropPending = (key, id) =>
    setPending(
      key,
      (store.pending[key] ?? []).filter((p) => p.id !== id),
    );

  function clearPick(proposalId) {
    const next = { ...store.picks };
    delete next[proposalId];
    store.picks = next;
  }

  /**
   * Journal, hold for Undo when the policy says so, then send. Returns the
   * confirmed detail or null.
   * @param {{ key: string, action: string, body: any, text: string, proposalId?: string, optimistic?: any, restoreDraft?: string, copy?: { holding: string, done: string } | null, send: (body: any) => Promise<any> }} job
   */
  async function heldSend(job) {
    const { workspaceKey, threadId } = splitRowKey(job.key);
    const scope = scopeOf(workspaceKey);
    let target;
    const createdAt = store.now();
    const epoch = store.epoch;
    const holdMs = holdMsFor(job.action);
    try {
      target = await store.journal.record(scope, {
        action: job.action,
        workspaceKey,
        threadId,
        body: job.body,
        createdAt,
        holdUntil: createdAt + holdMs,
      });
    } catch (error) {
      if (epoch !== store.epoch || store.disposed) return null;
      if (job.proposalId) clearPick(job.proposalId);
      store.banner = {
        key: job.key,
        tone: "warn",
        text:
          error?.message ||
          "This device could not save your message, so it was not sent.",
      };
      return null;
    }
    // The text is journaled: the composer's device draft must go now, even
    // when the reader moved on and the composer is no longer mounted to
    // clear it, or returning to the thread restores it for a second Send.
    if (job.clearsDraft)
      void store.journal.clearReplyDraft?.(
        scope,
        workspaceKey,
        threadId,
        job.restoreDraft ?? job.text,
      );
    if (epoch !== store.epoch || store.disposed) return null;
    job.onJournaled?.();
    const id = job.body.request_key;
    setPending(job.key, [
      ...(store.pending[job.key] ?? []),
      {
        id,
        body: job.text,
        subject: job.body?.subject ?? "",
        payload: job.body,
        createdAt,
        expired: false,
        state: holdMs > 0 ? "holding" : "sending",
        action: job.action,
        // The list and counts show this move from now until it is undone or
        // fails. A core action's destination is not guessed.
        optimistic: job.optimistic ?? null,
        target,
        scope,
      },
    ]);
    const recipient = job.copy ? null : store.recipientFor(job.key);
    const notice = {
      key: job.key,
      proposalId: job.proposalId ?? "",
      text:
        job.copy?.holding ??
        (job.action === "note"
          ? "Saving note…"
          : `Sending to ${agentName(recipient)}…`),
    };
    // A decision leaves at once: no hold, so there is no Undo to offer.
    if (holdMs <= 0) {
      store.banner = bannerFor("sending", notice);
      return dispatch(job, { id, target, scope });
    }
    const hold = new AbortController();
    holds.set(job.key, { hold, id, target, scope, job });
    store.banner = bannerFor("holding", notice);
    const waited = await delay(holdMs, hold.signal);
    if (!waited) return null;
    holds.delete(job.key);
    return dispatch(job, { id, target, scope });
  }

  async function dispatch(job, { id, target, scope }) {
    updatePending(job.key, id, { state: "sending", error: "" });
    // The hold is over: this banner's Undo can no longer take the send back.
    if (store.banner?.key === job.key && store.banner.undo)
      store.banner = bannerFor("sending", store.banner);
    const fromMailbox = store.rowByKey(job.key)?.mailbox ?? store.mailbox;
    const epoch = store.beginWrite(job.key);
    if (id) sendingKeys.add(id);
    try {
      const detail = await sendWithRetry(() => {
        if (epoch !== store.epoch || store.disposed)
          throw new Error("Reader changed.");
        return job.send(job.body);
      });
      await store.journal.confirm(scope, target).catch(() => {});
      if (epoch !== store.epoch) return detail;
      dropPending(job.key, id);
      if (job.proposalId) clearPick(job.proposalId);
      const key = detail?.thread?.thread_id
        ? rowKey(splitRowKey(job.key).workspaceKey, detail.thread.thread_id)
        : job.key;
      const moved = detail?.thread?.mailbox ?? fromMailbox;
      const here = key === store.selectedKey;
      const leftToDone = Boolean(detail) && moved === "done" && moved !== store.mailbox;
      const nextKey =
        here && leftToDone
          ? nextRowKey(store.liveRows, key, store.mailbox)
          : "";
      if (detail && here && moved !== store.mailbox && !leftToDone)
        store.holdGhost(key, moved);
      if (detail) {
        store.patchCounts(key, fromMailbox, moved);
        store.applyMutation(key, detail);
        if (leftToDone) {
          store.rows = store.rows.filter((r) => r.key !== key);
          if (store.ghost?.row?.key === key) store.ghost = null;
        }
      }
      const copy = job.copy
        ? {
            text:
              moved === "done" || !detail
                ? job.copy.done
                : job.copy.done.replace(
                    "Moved to Done.",
                    movedCopy(moved, detail.thread),
                  ),
            tone: "",
          }
        : sentCopy({
            action: job.action,
            from: fromMailbox,
            thread: detail?.thread,
            agent: store.recipientFor(key) ?? detail?.thread?.owner_agent,
            peers: compactHostLabels(
              store.agentsFor?.(splitRowKey(key).workspaceKey),
            ),
          });
      if (leftToDone) {
        store.ghost = null;
        if (here) {
          store.banner = null;
          if (nextKey) {
            void store.select(nextKey);
            store.showToast(copy.text);
          } else if (store.mailbox === "inbox" && !store.hasFilters) {
            store.select("");
            store.zeroNote = { text: copy.text, undo: false };
          } else {
            store.select("");
            store.showToast(copy.text);
          }
        } else {
          store.showToast(copy.text);
        }
      } else {
        store.banner = bannerFor("sent", {
          key,
          proposalId: job.proposalId,
          text: copy.text,
          tone: copy.tone,
          resolve: !job.copy && moved !== "done",
          next: fromMailbox === "inbox",
        });
      }

      return detail;
    } catch (error) {
      if (epoch !== store.epoch) return null;
      if (job.action === "decide" && error?.status === 409)
        return await reviewChanged(job, { id, target, scope });
      const uncertain = Boolean(error?.uncertain);
      updatePending(job.key, id, {
        state: "failed",
        error: uncertain
          ? "Still trying to reach the workspace. Your message is saved on this device."
          : error?.message || "This could not be sent.",
        uncertain,
      });
      if (job.proposalId) clearPick(job.proposalId);
      // Definitive failures stay journaled until the reader edits them.
      store.banner = bannerFor("failed", {
        key: job.key,
        text: uncertain
          ? "Not confirmed yet. It will be retried."
          : `Not sent. ${error?.message ?? ""}`.trim(),
        retry: { id, target, scope, job },
      });
      return null;
    } finally {
      if (id) sendingKeys.delete(id);
      store.finishWrite(epoch);
    }
  }

  /**
   * The proposal changed under a pick. Retrying the same revision can only
   * fail again, so drop the pick, keep the comment as a draft and reload.
   */
  async function reviewChanged(job, { id, target, scope }) {
    await store.journal.confirm(scope, target).catch(() => {});
    dropPending(job.key, id);
    if (job.proposalId) clearPick(job.proposalId);
    if (job.body.note && !store.drafts[job.key])
      putDraftBack(job.key, scope, job.body.note);
    store.banner = bannerFor("failed", {
      key: job.key,
      text: "This ask changed before your choice arrived, so your choice was not recorded. Review it and choose again.",
    });
    void store.loadDetail(job.key, { quiet: true });
    return null;
  }

  function putDraftBack(key, scope, draft) {
    store.setDraft(key, draft);
    const { workspaceKey, threadId } = splitRowKey(key);
    void store.journal.restoreReplyDraft?.(scope, workspaceKey, threadId, draft);
  }

  /** Undo during the hold window, or the inverse of the last state change. */
  async function undo(key) {
    const explicit = key !== undefined;
    const targetKey = explicit ? key : store.banner?.key;
    const held = targetKey ? holds.get(targetKey) : null;
    if (held) {
      held.hold.abort();
      holds.delete(targetKey);
      await store.journal.confirm(held.scope, held.target).catch(() => {});
      dropPending(targetKey, held.id);
      if (held.job.proposalId) clearPick(held.job.proposalId);
      if (held.job.restoreDraft) {
        putDraftBack(targetKey, held.scope, held.job.restoreDraft);
        if (held.job.action === "note") setNoteMode(targetKey, true);
      }
      store.banner = null;
      return;
    }
    // A send whose hold expired has nothing left to undo. Never fall through
    // to a toast's or zero-note's inverse when the banner's own Undo was
    // called: that belongs to another action. Unscoped calls (e.g. InboxZero)
    // still reach zeroNote.inverse.
    const b = store.banner;
    if (explicit && b && b.key === targetKey && !b.inverse && !b.undo) return;
    const inverse =
      store.banner?.inverse ?? store.zeroNote?.inverse ?? store.toast?.undo;
    store.banner = null;
    store.toast = null;
    store.zeroNote = null;
    if (typeof inverse === "function") await inverse();
  }

  /** @param {{ returnAfterSeconds?: number }} [options] Desk follow-ups only */
  function reply(key, text, { returnAfterSeconds } = {}) {
    const body = String(text ?? "").trim();
    if (!body) return Promise.resolve(null);
    const { workspaceKey, threadId } = splitRowKey(key);
    const to = store.recipientFor(key);
    // No resolvable destination (a pinned recipient that can no longer take
    // replies, or no active agent): never let core default it to the owner.
    if (!to?.id) {
      store.showToast("Choose who gets this reply first.");
      return Promise.resolve(null);
    }
    const payload = {
      body,
      to_actor_id: to.id,
      mention_actor_ids: mentionedAgentIds(
        body,
        store.agentsFor(workspaceKey),
        to?.id,
      ),
      notify_mode: "original",
      ...(returnAfterSeconds
        ? { return_after_seconds: returnAfterSeconds }
        : {}),
      request_key: newRequestKey(),
    };
    return heldSend({
      key,
      action: "reply",
      optimistic: replyDestination({
        desk: isDeskWorkspace(store, workspaceKey),
        row: store.rowByKey(key),
        entries: store.details[key]?.detail?.entries,
      }),
      body: payload,
      text: body,
      restoreDraft: body,
      clearsDraft: true,
      onJournaled: () => store.setDraft(key, ""),
      send: (b) => store.clientFor(key).reply(threadId, b),
    });
  }

  /** Keep a note on the thread. It never moves the thread or wakes anyone. */
  function note(key, text) {
    const body = String(text ?? "").trim();
    if (!body) return Promise.resolve(null);
    const { threadId } = splitRowKey(key);
    return heldSend({
      key,
      action: "note",
      body: { body, request_key: newRequestKey() },
      text: body,
      restoreDraft: body,
      clearsDraft: true,
      onJournaled: () => {
        store.setDraft(key, "");
        setNoteMode(key, false);
      },
      send: (b) => store.clientFor(key).note(threadId, b),
    });
  }

  /**
   * Choose option `index` of `proposal`. The typed option (action, outcome)
   * comes from the entry itself, so a number-key pick and a click send the
   * same body. A hand-off needs an agent: without one the picker opens.
   */
  function pick(key, proposal, index, given, comment = "", extra = {}) {
    if (!proposal?.inbox_item_id || store.picks[proposal.id] !== undefined)
      return Promise.resolve(null);
    const option =
      decisionOptions(proposal).find((o) => o.index === index) ??
      (given?.label
        ? {
            index,
            label: String(given.label),
            action: String(given.action ?? ""),
            outcome: String(given.outcome || "answered"),
          }
        : null);
    if (!option) return Promise.resolve(null);
    const handoffActorId = String(extra?.handoffActorId ?? "").trim();
    if (option.action === HANDOFF_ACTION && !handoffActorId) {
      store.handoffAsk = proposal.id;
      return Promise.resolve(null);
    }
    store.handoffAsk = "";
    const { workspaceKey, threadId } = splitRowKey(key);
    const core = isCoreAction(proposal);
    const to = core ? null : store.recipientFor(key);
    store.picks = { ...store.picks, [proposal.id]: index };
    store.justPicked = proposal.id;
    setTimeout(() => {
      if (store.justPicked === proposal.id) store.justPicked = "";
    }, 1100);
    const text = String(comment ?? "").trim();
    const copy = core
      ? coreActionCopy(option, String(extra?.handoffName ?? ""))
      : null;
    return heldSend({
      key,
      action: "decide",
      proposalId: proposal.id,
      text: text ? `${option.label}\n\n${text}` : option.label,
      restoreDraft: text,
      clearsDraft: Boolean(text),
      copy,
      optimistic: core
        ? null
        : decideDestination({ desk: isDeskWorkspace(store, workspaceKey) }),
      onJournaled: () => {
        if (text) store.setDraft(key, "");
      },
      body: decideBody(proposal, option, {
        note: text,
        toActorId: to?.id ?? "",
        handoffActorId,
        // The revision on screen; the list row may already be newer.
        proposalRevision:
          store.details[key]?.detail?.thread?.proposal_revision,
        requestKey: newRequestKey(),
      }),
      send: (b) => store.clientFor(key).decide(threadId, b),
    });
  }

  /** Seal one verdict per checklist item. The caller checks completeness. */
  async function decideItems(key, proposal, verdicts, comment = "") {
    if (!proposal?.inbox_item_id || store.picks[proposal.id] !== undefined)
      return null;
    const { workspaceKey, threadId } = splitRowKey(key);
    const text = String(comment ?? "").trim();
    const summary = `Checklist: ${verdictCounts(verdicts)}`;
    // No option is chosen; a held pick only marks the proposal as decided.
    store.picks = { ...store.picks, [proposal.id]: -1 };
    const detail = await heldSend({
      key,
      action: "decide",
      proposalId: proposal.id,
      text: text ? `${summary}\n\n${text}` : summary,
      restoreDraft: text,
      clearsDraft: Boolean(text),
      optimistic: decideDestination({ desk: isDeskWorkspace(store, workspaceKey) }),
      onJournaled: () => {
        if (text) store.setDraft(key, "");
      },
      body: checklistBody(proposal, { ...verdicts }, {
        note: text,
        toActorId: store.recipientFor(key)?.id ?? "",
        proposalRevision:
          store.details[key]?.detail?.thread?.proposal_revision,
        requestKey: newRequestKey(),
      }),
      send: (b) => store.clientFor(key).decide(threadId, b),
    });
    if (detail) {
      const drafts = { ...store.itemVerdicts };
      delete drafts[verdictDraftKey(proposal)];
      store.itemVerdicts = drafts;
    }
    return detail;
  }

  /** Resend a failed item with its original body and key. */
  function retry(banner = store.banner) {
    const r = banner?.retry;
    if (!r) return Promise.resolve(null);
    store.banner = null;
    return dispatch(r.job, r);
  }

  /**
   * Resend a failed pending item. Within the replay-age window this reuses the
   * original request_key; expired or unknown-age records refuse same-key retry
   * and require an explicit `asNew: true` call that mints a fresh request_key.
   */
  async function retryPending(key, id, { asNew = false } = {}) {
    const item = (store.pending[key] ?? []).find((p) => p.id === id);
    if (!item || !item.payload) return null;
    const { workspaceKey, threadId } = splitRowKey(key);
    const client = store.workspace(workspaceKey)?.client;
    if (!client) return null;
    const send = {
      reply: (b) => client.reply(threadId, b),
      note: (b) => client.note(threadId, b),
      decide: (b) => client.decide(threadId, b),
    }[item.action];
    if (!send) return null;

    const ageMs =
      typeof item.createdAt === "number"
        ? store.now() - item.createdAt
        : Infinity;
    const expired = !(ageMs >= 0 && ageMs <= autoRetryMaxAgeMs);
    if (expired && !asNew) {
      updatePending(key, id, {
        expired: true,
        error:
          "Confirmation window expired. Use Retry as new to send with a fresh key (may duplicate).",
      });
      return null;
    }

    let payload = item.payload;
    let nextId = item.id;
    let nextTarget = item.target;
    if (expired && asNew) {
      const freshKey = newRequestKey();
      const freshCreatedAt = store.now();
      payload = { ...item.payload, request_key: freshKey };
      try {
        nextTarget = await store.journal.record(item.scope, {
          action: item.action,
          workspaceKey,
          threadId,
          body: payload,
          createdAt: freshCreatedAt,
        });
      } catch (error) {
        store.showToast(
          error?.message || "This device could not save the retry.",
        );
        return null;
      }
      await store.journal.confirm(item.scope, item.target).catch(() => {});
      nextId = freshKey;
      updatePending(key, id, {
        id: nextId,
        target: nextTarget,
        payload,
        createdAt: freshCreatedAt,
        expired: false,
      });
    }
    if (store.banner?.retry?.id === id) store.banner = null;
    return dispatch(
      {
        key,
        action: item.action,
        body: payload,
        text: item.body,
        send,
      },
      { id: nextId, target: nextTarget, scope: item.scope },
    );
  }

  /** Explicitly discard a failed pending item only after its journal entry clears. */
  async function discardPending(key, id) {
    const item = (store.pending[key] ?? []).find((p) => p.id === id);
    if (!item) return;
    try {
      await store.journal.confirm(item.scope, item.target);
    } catch (error) {
      store.showToast(
        error?.message ||
          "Could not clear the saved item from this device. Try again.",
      );
      return;
    }
    dropPending(key, id);
    if (store.banner?.retry?.id === id) store.banner = null;
  }

  /** Take a failed reply back into the composer before removing its journal record. */
  async function editFailed(key, id) {
    const item = (store.pending[key] ?? []).find((p) => p.id === id);
    // An uncertain send may already have landed. Editing would drop its
    // request_key, and the edited resend could post it a second time.
    if (!item || !["reply", "note"].includes(item.action) || item.uncertain)
      return;
    if (store.drafts[key] && store.drafts[key] !== item.body) {
      store.showToast("Save your current draft before editing this reply.");
      return;
    }
    if (store.journal.durable?.(item.scope)) {
      const { workspaceKey, threadId } = splitRowKey(key);
      if (
        !(await store.journal.restoreReplyDraft(
          item.scope,
          workspaceKey,
          threadId,
          item.body,
        ))
      ) {
        store.showToast(
          "Could not save this draft. Copy the reply and try again.",
        );
        return;
      }
      if (store.disposed || store.drafts[key]) return;
    }
    store.setDraft(key, item.body);
    setNoteMode(key, item.action === "note");
    void store.journal.confirm(item.scope, item.target).catch(() => {});
    dropPending(key, id);
    store.banner = null;
  }

  /** Send any held message now (navigating away must not drop it). */
  function flush() {
    for (const [key, held] of holds) {
      held.hold.abort();
      holds.delete(key);
      void dispatch(held.job, held);
    }
  }

  const transitions = createInboxTransitions(store);
  /** Resend everything a previous visit left unconfirmed, with original keys. */
  async function recover(lease) {
    const epoch = store.epoch;
    const inactive = () =>
      epoch !== store.epoch || store.disposed || (lease && !lease.isHeld());
    let nextHold = Infinity;
    for (const ws of store.workspaces) {
      let rows = [];
      try {
        rows = await store.journal.pending(ws.scope ?? "");
      } catch (error) {
        if (lease) throw error;
        continue;
      }
      for (const rec of rows) {
        if (inactive()) return;
        const replay = transitions.recover(ws, rec);
        if (replay) {
          await replay;
          continue;
        }
        const t = rec.threadId;
        const key = rowKey(ws.key, t);
        const id = rec.body?.request_key || rec.target;
        // An Undo hold is journaled, so another tab waits it out too. A POST
        // already running here is not in `holds` when the send is a decision:
        // it leaves at once and its holdUntil is already due. Leave that
        // record until the POST settles, so a remount keeps the same key.
        if (
          holds.has(key) ||
          sendingKeys.has(id) ||
          (rec.holdUntil && store.now() < rec.holdUntil)
        ) {
          if (rec.holdUntil > store.now())
            nextHold = Math.min(nextHold, rec.holdUntil);
          continue;
        }
        const send = {
          reply: (b) => ws.client.reply(t, b),
          note: (b) => ws.client.note(t, b),
          decide: (b) => ws.client.decide(t, b),
        }[rec.action];
        if (!send) continue;
        const text =
          rec.body?.body ||
          rec.body?.note ||
          rec.body?.response_text ||
          (rec.body?.item_verdicts
            ? `Checklist: ${verdictCounts(rec.body.item_verdicts)}`
            : "");
        const ageMs =
          typeof rec.createdAt === "number"
            ? store.now() - rec.createdAt
            : Infinity;
        if (!(ageMs >= 0 && ageMs <= autoRetryMaxAgeMs)) {
          const existing = store.pending[key] ?? [];
          if (!existing.some((p) => p.id === id)) {
            setPending(key, [
              ...existing,
              {
                id,
                body: text,
                subject: rec.body?.subject ?? "",
                payload: rec.body,
                createdAt:
                  typeof rec.createdAt === "number" ? rec.createdAt : null,
                expired: true,
                state: "failed",
                action: rec.action,
                target: rec.target,
                scope: ws.scope ?? "",
                error: "Saved on this device. Retry when ready.",
              },
            ]);
          }
          continue;
        }
        try {
          await sendWithRetry(
            () => {
              if (inactive()) throw new Error("Reader changed.");
              return send(rec.body);
            },
            { attempts: 2 },
          );
          await store.journal.confirm(ws.scope ?? "", rec.target);
          if (!inactive()) dropPending(key, id);
        } catch (error) {
          if (inactive()) return;
          if (error?.uncertain && !lease) continue;
          // Keep unconfirmed work visible for retry with its original key.
          const existing = store.pending[key] ?? [];
          if (!existing.some((p) => p.id === id)) {
            setPending(key, [
              ...existing,
              {
                id,
                body: text,
                subject: rec.body?.subject ?? "",
                payload: rec.body,
                createdAt:
                  typeof rec.createdAt === "number" ? rec.createdAt : null,
                expired: false,
                uncertain: Boolean(error?.uncertain),
                state: "failed",
                action: rec.action,
                target: rec.target,
                scope: ws.scope ?? "",
                error: error?.message || "This could not be sent.",
              },
            ]);
          }
        }
      }
    }
    return nextHold;
  }

  return {
    reply,
    note,
    pick,
    decideItems,
    undo,
    retry,
    retryPending,
    discardPending,
    editFailed,
    ...transitions,
    recover,
    flush,
    dispose() {
      for (const { hold } of holds.values()) hold.abort();
      holds.clear();
    },
  };
}
