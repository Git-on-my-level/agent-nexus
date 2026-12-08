import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  InboxThreadsStore,
  singleWorkspaceSource,
} from "../../src/lib/inboxThreadsStore.svelte.js";
import { UNDO_WINDOW_MS } from "../../src/lib/inboxThreadActions.js";
import { createSendJournal } from "../../src/lib/inboxThreadSend.js";

const WS = "acme/omi";
const KEY = (id) => `${WS}|${id}`;
const claude = {
  id: "actor:claude",
  display: "claude",
  host: "dev-box",
  wake_state: "online",
};
const codex = {
  id: "actor:codex",
  display: "codex",
  host: "dev-box",
  wake_state: "online",
};

function thread(id, extra = {}) {
  return {
    thread_id: id,
    ref: `thread:${id}`,
    subject: `Subject ${id}`,
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: claude,
    last_activity_at: "2026-12-07T10:00:00Z",
    ...extra,
  };
}

function detailOf(t, entries = []) {
  return { thread: t, entries, agents: [claude, codex], context: null };
}

/** An in-memory core with the threaded inbox contract. */
function fakeCore(initial) {
  const threads = new Map(initial.map((t) => [t.thread_id, t]));
  const calls = [];
  const move = (id, patch) => {
    threads.set(id, { ...threads.get(id), ...patch });
    return detailOf(threads.get(id));
  };
  const client = {
    list: vi.fn(async ({ mailbox }) => {
      const all = [...threads.values()];
      const counts = {
        inbox: 0,
        waiting: 0,
        snoozed: 0,
        done: 0,
        waiting_active: 0,
      };
      for (const t of all) counts[t.mailbox] += 1;
      return {
        threads: all.filter((t) => t.mailbox === mailbox),
        counts,
        agents: [claude, codex],
        default_recipient_actor_id: claude.id,
      };
    }),
    get: vi.fn(async (id) => detailOf(threads.get(id))),
    read: vi.fn(async (id, body) => {
      calls.push(["read", id, body]);
      threads.set(id, { ...threads.get(id), unread: body.unread });
      return { thread_id: id, unread: body.unread };
    }),
    reply: vi.fn(async (id, body) => {
      calls.push(["reply", id, body]);
      return move(id, { mailbox: "waiting", turn: "waiting_on_agent" });
    }),
    decide: vi.fn(async (id, body) => {
      calls.push(["decide", id, body]);
      return move(id, { mailbox: "waiting" });
    }),
    resolve: vi.fn(async (id, body) => {
      calls.push(["resolve", id, body]);
      return move(id, { mailbox: "done", turn: "none" });
    }),
    reopen: vi.fn(async (id, body) => {
      calls.push(["reopen", id, body]);
      return move(id, { mailbox: "inbox" });
    }),
    snooze: vi.fn(async (id, body) => {
      calls.push(["snooze", id, body]);
      return move(id, {
        mailbox: body.until ? "snoozed" : "inbox",
        snoozed_until: body.until ?? "",
      });
    }),
    reroute: vi.fn(async (id, body) => {
      calls.push(["reroute", id, body]);
      return move(id, {
        owner_agent: body.to_actor_id === codex.id ? codex : claude,
      });
    }),
    compose: vi.fn(async (body) => {
      calls.push(["compose", body]);
      const t = thread("new1", { subject: body.subject, mailbox: "waiting" });
      threads.set(t.thread_id, t);
      return detailOf(t);
    }),
    fork: vi.fn(),
  };
  return { client, calls, threads };
}

function makeStore(core, journal = createSendJournal()) {
  const source = singleWorkspaceSource({
    key: WS,
    label: "omi",
    organizationSlug: "acme",
    workspaceSlug: "omi",
    client: core.client,
    scope: "scope",
  });
  return new InboxThreadsStore(source, { journal });
}

const flush = async () => {
  for (let i = 0; i < 6; i += 1) await Promise.resolve();
};

describe("threaded inbox store", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("loads the mailbox with composite keys, counts and agents", async () => {
    const core = fakeCore([thread("a"), thread("b", { mailbox: "waiting" })]);
    const store = makeStore(core);
    await store.refresh();
    expect(store.visibleRows.map((r) => r.key)).toEqual([KEY("a")]);
    expect(store.counts).toMatchObject({ inbox: 1, waiting: 1 });
    expect(store.agentsFor(WS).map((a) => a.id)).toEqual([claude.id, codex.id]);
    expect(store.defaultRecipient(WS)).toBe(claude.id);
  });

  it("marks a thread read when it is opened and loads its detail", async () => {
    const core = fakeCore([thread("a", { unread: true })]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    await flush();
    expect(core.calls).toContainEqual(["read", "a", { unread: false }]);
    expect(store.detail.thread.thread_id).toBe("a");
    expect(store.selectedRow.unread).toBe(false);
  });

  it("holds a reply for Undo, then sends it once and stays on the thread", async () => {
    const core = fakeCore([thread("a"), thread("b")]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    await flush();

    const sent = store.actions.reply(KEY("a"), "Ship it @codex");
    await flush();
    expect(store.pending[KEY("a")][0]).toMatchObject({
      body: "Ship it @codex",
      state: "holding",
    });
    expect(store.banner).toMatchObject({ undo: true });
    expect(core.client.reply).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
    await sent;
    expect(core.client.reply).toHaveBeenCalledTimes(1);
    const body = core.calls.find((c) => c[0] === "reply")[2];
    expect(body).toMatchObject({
      body: "Ship it @codex",
      to_actor_id: claude.id,
      mention_actor_ids: [codex.id],
      resolve: false,
    });
    expect(body.request_key).toBeTruthy();
    // No auto-advance: still on the thread, kept in the list as moved.
    expect(store.selectedKey).toBe(KEY("a"));
    expect(store.visibleRows.find((r) => r.key === KEY("a")).ghostOf).toBe(
      "waiting",
    );
    expect(store.banner).toMatchObject({ resolve: true, next: true });
    expect(store.banner.text).toBe(
      "Sent to claude on dev-box. Moved to Waiting.",
    );
    expect(store.pending[KEY("a")]).toBeUndefined();
    expect(await store.journal.pending("scope")).toEqual([]);
  });

  it("Undo inside the window never sends and hands the text back", async () => {
    const core = fakeCore([thread("a")]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    const sent = store.actions.reply(KEY("a"), "Wait, not yet");
    await flush();
    await store.actions.undo(KEY("a"));
    await sent;
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS * 2);
    expect(core.client.reply).not.toHaveBeenCalled();
    expect(store.drafts[KEY("a")]).toBe("Wait, not yet");
    expect(store.pending[KEY("a")]).toBeUndefined();
    expect(await store.journal.pending("scope")).toEqual([]);
  });

  it("picks an option with the draft as a note and keeps the reader in place", async () => {
    const core = fakeCore([thread("a", { has_open_proposal: true })]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    store.setDraft(KEY("a"), "Watch the kill switch");
    const proposal = {
      id: "p1",
      kind: "proposal",
      inbox_item_id: "item-1",
      status: "open",
    };
    const picked = store.actions.pick(
      KEY("a"),
      proposal,
      0,
      { label: "Ship to 5%" },
      store.drafts[KEY("a")],
    );
    expect(store.picks.p1).toBe(0);
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
    await picked;
    expect(core.calls.find((c) => c[0] === "decide")[2]).toMatchObject({
      inbox_item_id: "item-1",
      proposal_index: 0,
      response_text: "Ship to 5%",
      note: "Watch the kill switch",
      outcome: "answered",
    });
    expect(store.picks.p1).toBeUndefined();
    expect(store.selectedKey).toBe(KEY("a"));
    expect(store.banner.proposalId).toBe("p1");
  });

  it("keeps a definitively rejected reply on screen for Edit", async () => {
    const core = fakeCore([thread("a")]);
    core.client.reply.mockRejectedValueOnce(
      Object.assign(new Error("Too long"), { uncertain: false }),
    );
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    const sent = store.actions.reply(KEY("a"), "A long message");
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
    await sent;
    const [item] = store.pending[KEY("a")];
    expect(item).toMatchObject({ state: "failed", error: "Too long" });
    expect(store.banner.retry).toBeTruthy();
    expect((await store.journal.pending("scope")).length).toBe(1);
    store.actions.editFailed(KEY("a"), item.id);
    await flush();
    expect(store.drafts[KEY("a")]).toBe("A long message");
    expect(await store.journal.pending("scope")).toEqual([]);
  });

  it("resolves explicitly, keeps the row as moved, and Undo reopens", async () => {
    const core = fakeCore([thread("a"), thread("b")]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    await store.actions.resolve(KEY("a"));
    expect(core.threads.get("a").mailbox).toBe("done");
    expect(store.banner).toMatchObject({ text: "Resolved. Moved to Done." });
    expect(store.visibleRows.find((r) => r.key === KEY("a")).ghostOf).toBe(
      "done",
    );
    await store.actions.undo(KEY("a"));
    await flush();
    expect(core.threads.get("a").mailbox).toBe("inbox");
  });

  it("resolving the last Inbox thread lands on Inbox Zero with Undo", async () => {
    const core = fakeCore([thread("a")]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    await store.actions.resolve(KEY("a"));
    expect(store.selectedKey).toBe("");
    expect(store.ghost).toBeNull();
    expect(store.zeroNote).toMatchObject({
      text: "Resolved. Moved to Done.",
      undo: true,
    });
    await store.actions.undo();
    await flush();
    expect(core.threads.get("a").mailbox).toBe("inbox");
    expect(store.zeroNote).toBeNull();
  });

  it("row quick actions on another thread toast instead of moving the reader", async () => {
    const core = fakeCore([thread("a"), thread("b")]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    await store.actions.snooze("2026-12-08T09:00:00Z", KEY("b"));
    expect(store.selectedKey).toBe(KEY("a"));
    expect(store.toast.text).toBe("Snoozed.");
    expect(store.visibleRows.some((r) => r.key === KEY("b"))).toBe(false);
  });

  it("composes into Waiting and selects the new thread", async () => {
    const core = fakeCore([thread("a")]);
    const store = makeStore(core);
    await store.refresh();
    await store.actions.compose({
      workspaceKey: WS,
      toActorId: codex.id,
      subject: "Pixel 8 crash",
      body: "Look into it",
    });
    expect(core.calls.find((c) => c[0] === "compose")[1]).toMatchObject({
      subject: "Pixel 8 crash",
      to_actor_id: codex.id,
    });
    expect(store.mailbox).toBe("waiting");
    expect(store.selectedKey).toBe(KEY("new1"));
  });

  it("recovers an unconfirmed reply with its original request key", async () => {
    const core = fakeCore([thread("a")]);
    const journal = createSendJournal();
    await journal.record("scope", {
      action: "reply",
      workspaceKey: WS,
      threadId: "a",
      body: { body: "from last visit", request_key: "orig-key" },
      createdAt: Date.now(),
    });
    const store = makeStore(core, journal);
    await store.actions.recover();
    expect(core.calls.find((c) => c[0] === "reply")[2].request_key).toBe(
      "orig-key",
    );
    expect(await journal.pending("scope")).toEqual([]);
  });

  it("reuses one request_key across retries of resolve", async () => {
    const core = fakeCore([thread("a")]);
    const keys = [];
    const baseResolve = core.client.resolve.getMockImplementation();
    core.client.resolve.mockImplementation(async (id, body) => {
      keys.push(body.request_key);
      if (keys.length === 1) {
        throw Object.assign(new Error("timeout"), { uncertain: true });
      }
      return baseResolve(id, body);
    });
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    const pending = store.actions.resolve(KEY("a"));
    await vi.runAllTimersAsync();
    await pending;
    expect(keys.length).toBe(2);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
  });

  it("routes replies to the composer override and reroutes ownership", async () => {
    const core = fakeCore([thread("a")]);
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    store.toOverride = { [KEY("a")]: codex.id };
    expect(store.recipientFor(KEY("a")).id).toBe(codex.id);
    await store.actions.reroute(codex.id, KEY("a"));
    expect(core.calls.find((c) => c[0] === "reroute")[2].to_actor_id).toBe(
      codex.id,
    );
    expect(store.toOverride[KEY("a")]).toBeUndefined();
    expect(store.banner.text).toContain("Handed to codex");
  });

  it("moves with J and K and stops at the ends", async () => {
    const core = fakeCore([
      thread("a", { last_activity_at: "2026-12-07T10:03:00Z" }),
      thread("b", { last_activity_at: "2026-12-07T10:02:00Z" }),
    ]);
    const store = makeStore(core);
    await store.refresh();
    expect(store.move(1)).toBe(KEY("a"));
    expect(store.move(1)).toBe(KEY("b"));
    expect(store.move(1)).toBe(KEY("b"));
    expect(store.move(-1)).toBe(KEY("a"));
  });
});
