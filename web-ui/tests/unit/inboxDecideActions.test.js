import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { inboxHarness } from "./inboxHarness.js";

const SYSTEM = {
  id: "system",
  display: "System",
  actor_kind: "system",
  lifecycle: "active",
  wake_state: "offline",
};
const claude = {
  id: "actor:claude",
  display: "claude",
  lifecycle: "active",
  wake_state: "online",
};

const WATCHER = {
  id: "ask-w",
  kind: "proposal",
  status: "open",
  inbox_item_id: "inbox:review:w",
  execution_mode: "core_action",
  options: [
    { label: "Retire loop", action: "retire_loop", outcome: "resolved" },
    { label: "Snooze 7d", action: "snooze_loop", outcome: "acknowledged" },
    { label: "Hand off to agent", action: "handoff_loop", outcome: "answered" },
  ],
};

function setup() {
  const h = inboxHarness({ agents: [claude] });
  const thread = {
    thread_id: "t-w",
    subject: "Loop health",
    mailbox: "inbox",
    owner_agent: SYSTEM,
  };
  const key = h.show(thread, { entries: [WATCHER] });
  h.client.decide.mockImplementation(async (id, body) => ({
    thread: { ...thread, mailbox: "done" },
    entries: [],
    body,
  }));
  return { ...h, key };
}

describe("deciding from the Inbox", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("applies a Core action straight to Done without a wake target", async () => {
    const { store, client, key } = setup();
    const ack = Promise.withResolvers();
    const decide = client.decide.getMockImplementation();
    client.decide.mockImplementationOnce((...args) =>
      ack.promise.then(() => decide(...args)),
    );
    const sent = store.actions.pick(key, WATCHER, 1, null, "");
    await vi.advanceTimersByTimeAsync(0);
    // A decision leaves at once: no Undo hold, and no Undo while it sends.
    expect(client.decide).toHaveBeenCalledTimes(1);
    expect(store.banner).toMatchObject({
      text: "Applying “Snooze 7d”…",
      undo: false,
    });
    ack.resolve();
    await sent;
    const [, body] = client.decide.mock.calls[0];
    expect(body).toMatchObject({
      inbox_item_id: "inbox:review:w",
      proposal_index: 1,
      action: "snooze_loop",
      outcome: "acknowledged",
      response_text: "Snooze 7d",
    });
    expect(body).not.toHaveProperty("to_actor_id");
    expect(body).not.toHaveProperty("notify_mode");
    expect(store.banner.text).toBe(
      "Health alerts snoozed for 7 days. Moved to Done.",
    );
    expect(store.banner.resolve).toBe(false);
  });

  it("opens the picker for a hand-off without an agent instead of sending", async () => {
    const { store, client, key } = setup();
    const result = await store.actions.pick(key, WATCHER, 2, null, "");
    expect(result).toBeNull();
    expect(store.handoffAsk).toBe("ask-w");
    expect(store.picks["ask-w"]).toBeUndefined();
    expect(client.decide).not.toHaveBeenCalled();
  });

  it("sends handoff_actor_id with the hand-off", async () => {
    const { store, client, key } = setup();
    const sent = store.actions.pick(key, WATCHER, 2, null, "", {
      handoffActorId: "actor:claude",
      handoffName: "claude",
    });
    await sent;
    expect(client.decide.mock.calls[0][1]).toMatchObject({
      action: "handoff_loop",
      proposal_index: 2,
      outcome: "answered",
      handoff_actor_id: "claude",
    });
    expect(store.handoffAsk).toBe("");
    expect(store.banner.text).toBe("Handed off to claude. Moved to Done.");
  });

  it("wakes the fallback agent, never System, for an agent ask on a System thread", async () => {
    const { store, client, key } = setup();
    const ask = {
      id: "ask-a",
      kind: "proposal",
      status: "open",
      inbox_item_id: "i-a",
      execution_mode: "agent_wake",
      options: [{ label: "Yes", action: "answer", outcome: "answered" }],
    };
    const sent = store.actions.pick(key, ask, 0, null, "");
    await sent;
    expect(client.decide.mock.calls[0][1]).toMatchObject({
      action: "answer",
      to_actor_id: "actor:claude",
      notify_mode: "original",
    });
  });
});
