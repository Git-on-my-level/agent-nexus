// One lane per reader and thread. A lost response retains the journal record
// and blocks later intents until the original request has a definite outcome.
import {
  agentHostLabel,
  agentName,
  rowKey,
  splitRowKey,
} from "./inboxThreadModel.js";
import { newRequestKey, sendWithRetry } from "./inboxThreadSend.js";
import { autoRetryMaxAgeMs } from "./replayPolicy.js";

export function createInboxTransitions(store) {
  const lanes = new Map();

  function describe({ key, action, body, client, threadId }) {
    const row = store.rowByKey(key);
    switch (action) {
      case "resolve":
        return {
          send: (payload) => client.resolve(threadId, payload),
          patch: { mailbox: "done", turn: "none" },
          pending: "Resolving…",
          done: "Resolved. Moved to Done.",
          inverse: () => reopen(key),
        };
      case "reopen":
        return {
          send: (payload) => client.reopen(threadId, payload),
          patch: { mailbox: "inbox", turn: "needs_human" },
          pending: "Reopening…",
          done: "Moved to Inbox.",
          inverse: () => resolve(key),
        };
      case "snooze": {
        const before = row?.snoozed_until;
        return {
          send: (payload) => client.snooze(threadId, payload),
          patch: {
            mailbox: body.until ? "snoozed" : "inbox",
            snoozed_until: body.until || "",
          },
          pending: body.until ? "Snoozing…" : "Moving to Inbox…",
          done: body.until ? "Snoozed." : "Moved to Inbox.",
          inverse: () => snooze(body.until ? null : before || null, key),
        };
      }
      case "reroute": {
        const from = row?.owner_agent;
        const agent = store
          .agentsFor(splitRowKey(key).workspaceKey)
          .find((a) => a.id === body.to_actor_id) ?? { id: body.to_actor_id };
        // Rerouting to the current owner retries delivery with a fresh wake.
        if (from?.id && from.id === body.to_actor_id)
          return {
            send: (payload) => client.reroute(threadId, payload),
            patch: {
              mailbox: "waiting",
              turn: "waiting_on_agent",
              delivery: {
                ...(row?.delivery ?? {}),
                state: "delivered",
                wake_status: "requested",
                retryable: false,
                stale_at: "",
              },
            },
            pending: "Retrying delivery…",
            done: `Retried delivery to ${agentName(from)}.`,
            inverse: null,
          };
        return {
          send: (payload) => client.reroute(threadId, payload),
          patch: {
            mailbox: "waiting",
            owner_agent: agent,
            turn: "waiting_on_agent",
          },
          pending: "Handing off…",
          done: `Handed to ${agentName(agent)}${agent.host ? ` on ${agentHostLabel(agent)}` : ""}. Reply or pick and it goes straight there.`,
          inverse: from?.id ? () => reroute(from.id, key) : null,
        };
      }
    }
  }

  function confirm(job, detail, feedback) {
    const { key, action } = job;
    const { done, inverse } = feedback;
    const here = store.selectedKey === key;
    const from = store.rowByKey(key)?.mailbox;
    const to = detail.thread.mailbox;
    if (here && to !== store.mailbox) store.holdGhost(key, to);
    if (action === "reroute" && store.toOverride[key] === job.override) {
      const next = { ...store.toOverride };
      delete next[key];
      store.toOverride = next;
    }
    store.patchCounts(key, from, to);
    store.applyMutation(key, detail);
    if (
      here &&
      to !== store.mailbox &&
      store.mailbox === "inbox" &&
      !store.liveRows.length &&
      !store.hasFilters
    ) {
      store.select("");
      store.ghost = null;
      store.banner = null;
      store.zeroNote = { text: done, undo: Boolean(inverse), inverse };
    } else if (here)
      store.banner = {
        key,
        text: done,
        inverse,
        next: store.mailbox === "inbox",
        fresh: true,
      };
    else store.showToast(done, { undo: inverse });
  }

  async function run(job) {
    const { key, scope, workspaceKey, threadId, action, body, client } = job;
    const valid = () =>
      job.epoch === store.epoch &&
      job.access === store.accessVersion(key) &&
      !store.disposed &&
      store.workspace(workspaceKey)?.client === client &&
      (store.workspace(workspaceKey)?.scope ?? "") === scope;
    if (!valid()) return false;
    const feedback = describe(job);
    const epoch = store.beginWrite(key);
    store.transitions = {
      ...store.transitions,
      [key]: { patch: feedback.patch, text: feedback.pending },
    };
    if (store.selectedKey === key)
      store.banner = { key, text: feedback.pending, inverse: feedback.inverse };
    else store.showToast(feedback.pending);
    try {
      if (!job.target) {
        // A click may beat the mount-time outbox recovery. Adopt any saved
        // identical intent before allocating a second server-side receipt.
        const saved = (await store.journal.pending(scope)).find(
          (r) =>
            r.workspaceKey === workspaceKey &&
            r.threadId === threadId &&
            isTransition(r.action),
        );
        if (saved) {
          const input = saved.body;
          if (!valid()) return false;
          if (
            saved.action !== action ||
            !Object.entries(job.input).every(([k, v]) => input[k] === v)
          ) {
            store.showToast("The previous change needs confirmation first.");
            job.prior = saved;
            return false;
          }
          job.target = saved.target;
          job.body = saved.body;
          job.createdAt = saved.createdAt;
        } else
          job.target = await store.journal.record(scope, {
            workspaceKey,
            threadId,
            action,
            body,
            createdAt: job.createdAt,
          });
      }
      if (!replayable(job)) {
        const current = await store.loadDetail(key, { quiet: true });
        if (!valid()) return false;
        if (!current?.thread)
          throw Object.assign(new Error("Check this thread again."), {
            uncertain: true,
          });
        await store.journal.confirm(scope, job.target);
        if (store.banner?.key === key) store.banner = null;
        store.showToast(
          "Confirmation expired. Check the current thread before acting again.",
        );
        return false;
      }
      const detail = await sendWithRetry(() => {
        if (!valid()) throw new Error("Reader changed.");
        return feedback.send(job.body);
      });
      if (!detail?.thread)
        throw Object.assign(new Error("Awaiting confirmation."), {
          uncertain: true,
        });
      if (valid()) confirm(job, detail, feedback);
      await store.journal.confirm(scope, job.target).catch(() => {
        if (valid())
          store.showToast(
            "Change confirmed. This device could not clear the saved request.",
          );
      });
      return true;
    } catch (error) {
      if (!valid()) return false;
      job.uncertain = Boolean(error?.uncertain);
      if (job.uncertain) {
        const text = "Awaiting confirmation. Retry to check this change.";
        const retry = () => submit(key, action, job.input);
        store.transitions = {
          ...store.transitions,
          [key]: { patch: feedback.patch, text, retry },
        };
        if (store.selectedKey === key)
          store.banner = {
            key,
            text,
            retryTransition: retry,
          };
        else store.showToast(text);
        store.invalidate();
      } else {
        if (job.target)
          await store.journal.confirm(scope, job.target).catch(() => {});
        if (!valid()) return false;
        if (store.banner?.key === key) store.banner = null;
        store.deny(key, error);
        store.showToast(
          error?.message || "That did not go through. Try again.",
        );
      }
      return false;
    } finally {
      if (valid() && !job.uncertain) {
        const next = { ...store.transitions };
        delete next[key];
        store.transitions = next;
      }
      store.finishWrite(epoch);
    }
  }

  const isTransition = (action) =>
    ["resolve", "reopen", "snooze", "reroute"].includes(action);
  const replayable = (record) =>
    Number.isFinite(record.createdAt) &&
    store.now() >= record.createdAt &&
    store.now() - record.createdAt <= autoRetryMaxAgeMs;

  function submit(key, action, input, record) {
    const { workspaceKey, threadId } = splitRowKey(key);
    const workspace = store.workspace(workspaceKey);
    if (!workspace?.client || store.disposed) return Promise.resolve(false);
    const scope = workspace.scope ?? "";
    const access = store.accessVersion(key);
    const laneKey = JSON.stringify([store.epoch, access, scope, key]);
    const previous = lanes.get(laneKey);
    const intent = JSON.stringify([action, input]);
    if (previous?.intent === intent && previous.running)
      return previous.running;
    if (previous?.uncertain && previous.intent !== intent) {
      store.showToast("Confirm the previous change first.");
      return Promise.resolve(false);
    }
    const saved = previous?.uncertain ? previous : record;

    const job = previous?.uncertain
      ? previous
      : {
          key,
          scope,
          workspaceKey,
          threadId,
          action,
          input,
          intent,
          client: workspace.client,
          epoch: store.epoch,
          access,
          body: saved?.body ?? { ...input, request_key: newRequestKey() },
          createdAt: saved ? saved.createdAt : store.now(),
          target: saved?.target,
          override: store.toOverride[key],
        };
    lanes.set(laneKey, job);
    job.uncertain = false;
    // Do not start the inverse until the prior response is known. If it
    // remains uncertain, keep that original job available for same-key retry.
    const result = previous?.running
      ? previous.running.then((ok) => {
          if (ok) return run(job);
          if (previous.uncertain) lanes.set(laneKey, previous);
          return false;
        })
      : run(job);
    job.running = result.finally(() => {
      job.running = null;
      if (!job.uncertain && lanes.get(laneKey) === job) lanes.delete(laneKey);
      if (job.prior && job.epoch === store.epoch)
        void recover(workspace, job.prior);
    });
    return job.running;
  }
  const resolve = (key = store.selectedKey) =>
    submit(key, "resolve", { reason: "" });
  const reopen = (key = store.selectedKey) => submit(key, "reopen", {});
  const snooze = (until, key = store.selectedKey) =>
    submit(key, "snooze", { until: until || null });
  const reroute = (toActorId, key = store.selectedKey) =>
    submit(key, "reroute", { to_actor_id: toActorId, note: "" });
  function recover(ws, rec) {
    if (!isTransition(rec.action) || rec.workspaceKey !== ws.key) return null;
    const { request_key, ...input } = rec.body;
    if (!request_key) return null;
    return submit(rowKey(ws.key, rec.threadId), rec.action, input, rec);
  }
  /** Retry delivery to the thread's current owner (Retry / Nudge). */
  const retryDelivery = (key = store.selectedKey) => {
    const owner = store.rowByKey(key)?.owner_agent?.id;
    return owner ? reroute(owner, key) : null;
  };
  return { resolve, reopen, snooze, reroute, retryDelivery, recover };
}
