import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  SEND_POLICY,
  SEND_STATES,
  UNDO_WINDOW_MS,
  bannerFor,
  holdMsFor,
} from "../../src/lib/inboxSendPolicy.js";
import { createSendJournal } from "../../src/lib/inboxThreadSend.js";
import {
  KEY,
  WS,
  fakeCore,
  flush,
  makeStore,
  thread,
} from "./inboxStoreFixtures.js";

describe("inbox send policy", () => {
  it("sends a decision at once and holds freeform text for Undo", () => {
    expect(UNDO_WINDOW_MS).toBe(4000);
    expect(SEND_POLICY.decide.holdMs).toBe(0);
    expect(SEND_POLICY.reply.holdMs).toBe(UNDO_WINDOW_MS);
    expect(holdMsFor("decide")).toBe(0);
    expect(holdMsFor("reply")).toBe(UNDO_WINDOW_MS);
    // An unknown action keeps the hold: holding is the safe default.
    expect(holdMsFor("unknown")).toBe(UNDO_WINDOW_MS);
    expect(SEND_STATES).toEqual(["holding", "sending", "sent", "failed"]);
  });

  it("offers Undo only while holding", () => {
    const ctx = { key: "k", proposalId: "p", text: "Sending to claude…" };
    expect(bannerFor("holding", ctx)).toEqual({
      key: "k",
      proposalId: "p",
      text: "Sending to claude…",
      undo: true,
      fresh: true,
    });
    expect(bannerFor("sending", ctx)).toEqual({
      key: "k",
      proposalId: "p",
      text: "Sending to claude…",
      undo: false,
      fresh: true,
    });
    const sent = bannerFor("sent", {
      key: "k",
      text: "Sent.",
      tone: "",
      resolve: true,
      next: false,
    });
    expect(sent).toEqual({
      key: "k",
      proposalId: "",
      text: "Sent.",
      tone: "",
      resolve: true,
      next: false,
      fresh: true,
    });
    const retry = { id: "r" };
    const failed = bannerFor("failed", { key: "k", text: "Not sent.", retry });
    expect(failed).toEqual({
      key: "k",
      tone: "warn",
      text: "Not sent.",
      retry,
    });
    for (const banner of [sent, failed]) expect(banner.undo).toBeFalsy();
    expect(bannerFor("bogus", ctx)).toBeNull();
  });
});

describe("inbox sends follow the policy", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const proposal = {
    id: "p1",
    kind: "proposal",
    inbox_item_id: "item-1",
    status: "open",
  };

  async function onThread() {
    const core = fakeCore([thread("a", { has_open_proposal: true })]);
    const journal = createSendJournal();
    const store = makeStore(core, journal);
    await store.refresh();
    store.select(KEY("a"));
    await flush();
    return { core, store, journal };
  }

  it("dispatches a pick with no hold, journaled first, and Undo is gone", async () => {
    const { core, store, journal } = await onThread();
    const ack = Promise.withResolvers();
    const decide = core.client.decide.getMockImplementation();
    core.client.decide.mockImplementationOnce((...args) =>
      ack.promise.then(() => decide(...args)),
    );
    const picked = store.actions.pick(KEY("a"), proposal, 0, {
      label: "Ship to 5%",
    });
    await vi.advanceTimersByTimeAsync(0);
    expect(core.client.decide).toHaveBeenCalledTimes(1);
    const [record] = await journal.pending("scope");
    expect(record.action).toBe("decide");
    expect(record.holdUntil).toBe(record.createdAt);
    expect(record.body.request_key).toBe(
      core.client.decide.mock.calls[0][1].request_key,
    );
    expect(store.pending[KEY("a")][0].state).toBe("sending");
    expect(store.banner).toMatchObject({ undo: false, proposalId: "p1" });

    // Undo while sending takes nothing back and does not clear the banner.
    await store.actions.undo(KEY("a"));
    expect(store.banner).toMatchObject({ key: KEY("a"), undo: false });
    expect(store.pending[KEY("a")]).toHaveLength(1);

    ack.resolve();
    await picked;
    expect(core.client.decide).toHaveBeenCalledTimes(1);
    expect(store.pending[KEY("a")]).toBeUndefined();
    expect(await journal.pending("scope")).toEqual([]);
  });

  it("does not send a decision again while that send is still in flight", async () => {
    const { core, store } = await onThread();
    const ack = Promise.withResolvers();
    const decide = core.client.decide.getMockImplementation();
    core.client.decide.mockImplementationOnce((...args) =>
      ack.promise.then(() => decide(...args)),
    );
    const picked = store.actions.pick(KEY("a"), proposal, 0, {
      label: "Ship to 5%",
    });
    await vi.advanceTimersByTimeAsync(0);
    expect(core.client.decide).toHaveBeenCalledTimes(1);

    // Leaving Inbox and coming back mounts the shell again. The store, and
    // this POST, are still here; recover must not replay the same key.
    await store.actions.recover();
    expect(core.client.decide).toHaveBeenCalledTimes(1);

    ack.resolve();
    await picked;
    expect(core.client.decide).toHaveBeenCalledTimes(1);
    expect(await store.journal.pending("scope")).toEqual([]);
  });

  it("still recovers a decision that no send has in flight", async () => {
    const { core, store, journal } = await onThread();
    const createdAt = store.now();
    await journal.record("scope", {
      action: "decide",
      workspaceKey: WS,
      threadId: "a",
      body: { request_key: "decide-key", response_text: "Ship to 5%" },
      createdAt,
      holdUntil: createdAt,
    });
    await store.actions.recover();
    expect(core.client.decide).toHaveBeenCalledTimes(1);
    expect(core.client.decide.mock.calls[0][1].request_key).toBe("decide-key");
    expect(await journal.pending("scope")).toEqual([]);
  });

  it("still holds a reply for the Undo window and drops Undo once it sends", async () => {
    const { core, store } = await onThread();
    const ack = Promise.withResolvers();
    const reply = core.client.reply.getMockImplementation();
    core.client.reply.mockImplementationOnce((...args) =>
      ack.promise.then(() => reply(...args)),
    );
    const sent = store.actions.reply(KEY("a"), "Ship it");
    await flush();
    expect(store.banner).toMatchObject({ undo: true });
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS - 100);
    expect(core.client.reply).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(110);
    expect(core.client.reply).toHaveBeenCalledTimes(1);
    expect(store.banner).toMatchObject({ undo: false });
    await store.actions.undo(KEY("a"));
    expect(store.pending[KEY("a")]).toHaveLength(1);
    ack.resolve();
    await sent;
    expect(store.pending[KEY("a")]).toBeUndefined();
  });

  it("blocks a pick when the device cannot journal it", async () => {
    const { core, store } = await onThread();
    store.journal.record = vi.fn(async () => {
      throw new Error("Storage is full.");
    });
    const picked = await store.actions.pick(KEY("a"), proposal, 0, {
      label: "Ship to 5%",
    });
    expect(picked).toBeNull();
    expect(core.client.decide).not.toHaveBeenCalled();
    expect(store.banner).toMatchObject({ tone: "warn" });
    expect(store.picks.p1).toBeUndefined();
  });
});
