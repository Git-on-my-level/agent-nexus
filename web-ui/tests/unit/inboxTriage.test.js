// @vitest-environment jsdom
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// These unit cases model one tab. Node's process-wide BroadcastChannel would
// connect unrelated jsdom fixtures; real cross-tab delivery is covered in e2e.
vi.hoisted(() => {
  window.BroadcastChannel = class {
    postMessage() {}
    close() {}
  };
});

const client = vi.hoisted(() => ({
  respondInboxItem: vi.fn(),
  capturedScopes: [],
}));
vi.mock("$lib/coreClient", () => ({
  coreClient: client,
  captureInboxResponseSender: () => {
    client.capturedScopes.push([
      get(currentOrganizationSlug),
      get(currentWorkspaceSlug),
      get(authenticatedAgent)?.actor_id,
    ]);
    return client.respondInboxItem.bind(client);
  },
}));

import {
  eventPhraseParts,
  shortActorName,
  updateDigest,
} from "../../src/lib/inboxDigest.js";
import {
  UNDO_WINDOW_MS,
  applyResponseOverlay,
  captureInboxResponseBinding,
  defaultNotifyMode,
  dismissInboxResponseFailure,
  dismissInboxResponseToast,
  flushInboxResponse,
  inboxResponseFailures,
  inboxResponseOverlay,
  inboxResponseToast,
  inboxUnsentResponses,
  recoverInboxResponses,
  queueInboxResponse,
  retryInboxResponse,
  resetInboxResponseQueue,
  undoInboxResponse,
} from "../../src/lib/inboxResponseQueue.js";
import {
  inboxShortcutAction,
  isTextEntryTarget,
} from "../../src/lib/inboxShortcuts.js";
import { buildInboxRows, filterMailbox } from "../../src/lib/inboxMailbox.js";
import { authenticatedAgent } from "../../src/lib/authSession.js";
import {
  currentOrganizationSlug,
  currentWorkspaceSlug,
} from "../../src/lib/workspaceContext.js";

import { listLocalWork } from "../../src/lib/localWorkStore.js";

beforeEach(async () => {
  await listLocalWork("", "inbox-send");
  localStorage.clear();
  Object.defineProperty(navigator, "locks", {
    configurable: true,
    value: { request: async (_name, callback) => callback() },
  });
});

function key(k, extra = {}) {
  return {
    key: k,
    target: document.body,
    defaultPrevented: false,
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
    ...extra,
  };
}

describe("answer snapshots", () => {
  beforeEach(() => {
    resetInboxResponseQueue();
    client.respondInboxItem.mockReset();
    client.capturedScopes.length = 0;
  });
  afterEach(() => resetInboxResponseQueue());

  it.each(["workspace", "organization"])(
    "sends a submitted custom reply once in its captured scope across a %s switch",
    async (change) => {
      vi.useFakeTimers();
      try {
        currentOrganizationSlug.set("org-a");
        currentWorkspaceSlug.set("workspace-a");
        authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
        client.respondInboxItem.mockResolvedValue({});
        queueInboxResponse({
          itemId: "inbox:private",
          item: { id: "inbox:private", title: "Private decision" },
          request: {
            response_text: "Use the smaller rollout first",
            outcome: "answered",
          },
          restore: { draft: "Use the smaller rollout first" },
          message: "Sent",
        });
        await vi.advanceTimersByTimeAsync(1_000);
        if (change === "workspace") currentWorkspaceSlug.set("workspace-b");
        if (change === "organization") currentOrganizationSlug.set("org-b");
        authenticatedAgent.set({ agent_id: "human-b", actor_id: "actor-b" });
        await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS);
        expect(client.respondInboxItem).toHaveBeenCalledTimes(1);
        expect(get(inboxResponseOverlay)).toEqual({});
        expect(get(inboxResponseToast)).toBeNull();
        currentOrganizationSlug.set("org-a");
        currentWorkspaceSlug.set("workspace-a");
        authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
        await vi.advanceTimersByTimeAsync(0);
        expect(client.capturedScopes).toEqual([
          ["org-a", "workspace-a", "actor-a"],
        ]);
        expect(client.respondInboxItem).toHaveBeenCalledWith(
          "inbox:private",
          expect.objectContaining({
            response_text: "Use the smaller rollout first",
          }),
        );
        await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS);
        expect(client.respondInboxItem).toHaveBeenCalledOnce();
      } finally {
        vi.useRealTimers();
      }
    },
  );

  it("restores an unsent reply's failure and idempotent retry only to its original reader", async () => {
    currentOrganizationSlug.set("org-a");
    currentWorkspaceSlug.set("workspace-a");
    authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
    let reject;
    client.respondInboxItem.mockReturnValue(
      new Promise((_, fail) => (reject = fail)),
    );
    queueInboxResponse({
      itemId: "inbox:private",
      request: { response_text: "Custom reply", outcome: "answered" },
      message: "Sent",
    });
    const sent = flushInboxResponse();
    await vi.waitFor(() =>
      expect(client.respondInboxItem).toHaveBeenCalledOnce(),
    );
    const originalRequest = client.respondInboxItem.mock.calls[0][1];
    currentWorkspaceSlug.set("workspace-b");
    authenticatedAgent.set({ agent_id: "human-b", actor_id: "actor-b" });
    reject(new Error("core unavailable"));
    await sent;
    expect(get(inboxResponseFailures)).toEqual({});
    currentWorkspaceSlug.set("workspace-a");
    authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
    expect(get(inboxResponseFailures)["inbox:private"].error).toBe(
      "The service could not confirm your response. Your text is kept on this device.",
    );
    client.respondInboxItem.mockResolvedValue({});
    await retryInboxResponse("inbox:private");
    expect(client.respondInboxItem.mock.calls[1][1]).toEqual(originalRequest);
  });

  it.each(["workspace", "reader", "organization", "logout"])(
    "does not replay a private snapshot after changing %s",
    async (change) => {
      currentOrganizationSlug.set("org-a");
      currentWorkspaceSlug.set("workspace-a");
      authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
      client.respondInboxItem.mockResolvedValue({});
      const item = {
        id: "inbox:private",
        kind: "ask",
        title: "Private decision",
        body: "Private content",
        subject_ref: "card:private",
      };
      queueInboxResponse({
        itemId: item.id,
        item,
        request: { response_text: "Proceed", outcome: "answered" },
        message: "Sent",
      });
      await flushInboxResponse();
      const oldOverlay = get(inboxResponseOverlay);
      expect(applyResponseOverlay([], oldOverlay)).toHaveLength(1);
      if (change === "workspace") currentWorkspaceSlug.set("workspace-b");
      if (change === "organization") currentOrganizationSlug.set("org-b");
      if (change === "reader")
        authenticatedAgent.set({ agent_id: "human-b", actor_id: "actor-b" });
      if (change === "logout") {
        authenticatedAgent.set(null);
        authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
      }
      expect(applyResponseOverlay([], oldOverlay)).toEqual([]);
      expect(get(inboxResponseOverlay)).toEqual({});
    },
  );

  it("ignores a response that completes after the reader changes", async () => {
    let resolve;
    client.respondInboxItem.mockReturnValue(
      new Promise((finish) => {
        resolve = finish;
      }),
    );
    authenticatedAgent.set({ agent_id: "human-a", actor_id: "actor-a" });
    queueInboxResponse({
      itemId: "inbox:private",
      item: { id: "inbox:private", title: "Private" },
      request: { response_text: "Proceed", outcome: "answered" },
      message: "Sent",
    });
    const sent = flushInboxResponse();
    authenticatedAgent.set({ agent_id: "human-b", actor_id: "actor-b" });
    resolve({});
    await sent;
    expect(get(inboxResponseOverlay)).toEqual({});
  });

  it.each(["Proceed", "Use the smaller rollout first"])(
    "retains the answered subject when open/history reads straddle %s",
    async (text) => {
      client.respondInboxItem.mockResolvedValue({});
      const item = {
        id: "inbox:ask",
        kind: "ask",
        subject_ref: "card:rollout",
        related_refs: ["card:rollout"],
        title: "Proceed?",
      };
      queueInboxResponse({
        itemId: item.id,
        item,
        request: {
          response_text: text,
          outcome: "answered",
          notify_mode: "none",
        },
        message: "Sent",
      });
      await flushInboxResponse();
      const items = applyResponseOverlay([], get(inboxResponseOverlay));
      const rows = buildInboxRows({
        work: [
          {
            ref: "card:rollout",
            phase: "blocked",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
        inboxItems: items,
      });
      expect(filterMailbox(rows, "needs-you")).toEqual([]);
      expect(items[0].response_text).toBe(text);
      const completed = {
        ...items[0],
        id: "completed:response",
        inbox_item_id: item.id,
      };
      expect(
        applyResponseOverlay([completed], get(inboxResponseOverlay)),
      ).toEqual([completed]);
    },
  );
});

describe("update digests", () => {
  const names = {
    "actor-leo": "Leo Park",
    "actor-nina": "Nina Vale",
    "actor-maya": "Maya Chen (Studio producer)",
  };
  const actorName = (id) => names[id] || "";

  it("groups by person and verb, newest person first", () => {
    const digest = updateDigest(
      [
        {
          type: "card_created",
          actor_id: "actor-leo",
          summary: "Card created: Parry tuning",
          refs: ["card:parry"],
        },
        {
          type: "document_revised",
          actor_id: "actor-nina",
          payload: { subject_title: "UI kit notes" },
          refs: ["document:ui-kit"],
        },
        {
          type: "message_posted",
          actor_id: "actor-leo",
          payload: { text: "x" },
        },
      ],
      { actorName },
    );
    expect(digest).toBe(
      "Leo created Parry tuning and commented · Nina revised UI kit notes",
    );
  });

  it("preserves older asks, answers and phase transitions after routine edits, including other actors", () => {
    const event = (type, actor_id = "claude", payload = {}) => ({
      type,
      actor_id,
      payload,
      refs: ["card:pilot"],
    });
    const digest = updateDigest(
      [
        event("card_updated"),
        event("card_created"),
        event("document_revised"),
        event("human_attention_requested", "claude", { kind: "ask" }),
        event("human_attention_responded"),
        event("card_moved", "claude", { column_key: "blocked" }),
        event("card_moved", "operator", { column_key: "done" }),
      ],
      { actorName: (id) => id, maxActors: 1 },
    );
    expect(digest).toContain("asked");
    expect(digest).toContain("answered an ask");
    expect(digest).toContain("to blocked");
    expect(digest).toContain("operator moved");
    expect(digest).toContain("to done");
    expect(digest.indexOf("answered an ask")).toBeLessThan(
      digest.indexOf("updated"),
    );
  });

  it("calls the reader You and drops a role from a name", () => {
    const events = [
      { type: "card_updated", actor_id: "actor-maya", refs: ["card:a"] },
      { type: "card_updated", actor_id: "actor-maya", refs: ["card:b"] },
    ];
    expect(updateDigest(events, { actorName })).toBe(
      "Maya updated 2 initiatives",
    );
    expect(updateDigest(events, { actorName, selfId: "actor-maya" })).toBe(
      "You updated 2 initiatives",
    );
    expect(shortActorName("codex on workstation-a")).toBe(
      "codex on workstation-a",
    );
  });

  it("falls back to a count when no events came with the group", () => {
    expect(updateDigest([], { unreadCount: 4 })).toBe("4 new changes");
  });

  it("splits a phrase around its object so the object can be a link", () => {
    expect(
      eventPhraseParts({
        verb: "moved {object} to review",
        objectTitle: "Bug bash",
      }),
    ).toEqual({ before: "moved ", object: "Bug bash", after: " to review" });
  });
});

describe("inbox response queue", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    currentOrganizationSlug.set("org-queue");
    currentWorkspaceSlug.set("workspace-queue");
    authenticatedAgent.set({
      agent_id: "human-queue",
      actor_id: "actor-queue",
    });
    resetInboxResponseQueue();
    client.respondInboxItem.mockReset();
    client.respondInboxItem.mockResolvedValue({ event: { id: "e1" } });
  });
  afterEach(() => {
    resetInboxResponseQueue();
    vi.useRealTimers();
  });

  const request = {
    response_text: "Ship it",
    outcome: "answered",
    notify_mode: "original",
  };

  it.each([
    [404, "not_found", "Ask is no longer open", false],
    [409, "conflict", "An unrelated conflict", false],
    [409, "idempotency_conflict", "Ask is no longer open", false],
    [409, "conflict", "Ask is no longer open", true],
    [409, "conflict", "this ask batch has already been answered", true],
  ])(
    "keeps failed %s responses and only marks explicit resolutions closed",
    async (status, code, message, closed) => {
      client.respondInboxItem.mockRejectedValueOnce(
        Object.assign(new Error("send failed"), {
          status,
          body: { error: { code, message } },
        }),
      );
      queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
      await flushInboxResponse();
      const original = client.respondInboxItem.mock.calls[0][1];
      expect(get(inboxResponseFailures)["inbox:a"].closed).toBe(closed);
      expect(get(inboxUnsentResponses)[0].request).toEqual(original);
      resetInboxResponseQueue();
      await recoverInboxResponses();
      expect(get(inboxUnsentResponses)[0].request).toEqual(original);
      await retryInboxResponse("inbox:a");
      expect(client.respondInboxItem).toHaveBeenLastCalledWith(
        "inbox:a",
        original,
      );
      expect(get(inboxUnsentResponses)).toEqual([]);
    },
  );

  it("commits the exact request once the undo window closes", async () => {
    queueInboxResponse({ itemId: "inbox:a", request, message: "Sent to Omar" });
    expect(client.respondInboxItem).not.toHaveBeenCalled();
    expect(get(inboxResponseToast)).toMatchObject({ state: "pending" });
    expect(get(inboxResponseOverlay)["inbox:a"]).toMatchObject({
      status: "pending",
      outcome: "answered",
    });
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS);
    expect(client.respondInboxItem).toHaveBeenCalledTimes(1);
    expect(client.respondInboxItem).toHaveBeenCalledWith("inbox:a", {
      ...request,
      idempotency_key: expect.any(String),
    });
    expect(get(inboxResponseToast)).toMatchObject({ state: "sent" });
  });

  it("sends nothing when undone and hands back what was queued", async () => {
    queueInboxResponse({
      itemId: "inbox:a",
      request,
      message: "Sent",
      restore: { reply: "draft" },
    });
    const undone = undoInboxResponse();
    expect(undone).toMatchObject({
      itemId: "inbox:a",
      restore: { reply: "draft" },
    });
    expect(get(inboxUnsentResponses)).toEqual([]);
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS * 2);
    expect(client.respondInboxItem).not.toHaveBeenCalled();
    expect(get(inboxResponseOverlay)["inbox:a"]).toBeUndefined();
    expect(get(inboxResponseToast)).toBeNull();
  });

  it("does not send an undone response if restoring the draft then fails", async () => {
    queueInboxResponse({
      itemId: "inbox:a",
      request,
      message: "Sent",
      restore: { reply: "draft" },
    });
    const full = vi
      .spyOn(Storage.prototype, "setItem")
      .mockImplementation(() => {
        throw new Error("quota");
      });
    try {
      expect(undoInboxResponse()?.itemId).toBe("inbox:a");
      expect(get(inboxUnsentResponses)).toEqual([]);
    } finally {
      full.mockRestore();
    }
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS * 2);
    await recoverInboxResponses();
    expect(client.respondInboxItem).not.toHaveBeenCalled();
    expect(
      get(inboxUnsentResponses).filter((entry) => entry.state !== "attention"),
    ).toEqual([]);
  });

  it("commits the waiting response at once when another is queued", async () => {
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    queueInboxResponse({ itemId: "inbox:b", request, message: "B" });
    await vi.advanceTimersByTimeAsync(0);
    expect(client.respondInboxItem).toHaveBeenCalledWith("inbox:a", {
      ...request,
      idempotency_key: expect.any(String),
    });
    expect(undoInboxResponse()?.itemId).toBe("inbox:b");
  });

  it("puts a failed response back in front of the reader", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("core unavailable"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    expect(get(inboxResponseToast)).toMatchObject({
      state: "failed",
      error: expect.stringContaining("could not confirm"),
    });
    expect(get(inboxResponseOverlay)["inbox:a"]).toBeUndefined();
  });

  it("marks the item itself, so a failure outlives the toast", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    expect(get(inboxResponseFailures)["inbox:a"]).toMatchObject({
      error: expect.stringContaining("could not confirm"),
      outcome: "answered",
    });
    // The toast is dismissible; the mark on the item is not, because the item
    // is still unanswered and that is what the reader has to come back to.
    dismissInboxResponseToast();
    expect(get(inboxResponseToast)).toBeNull();
    expect(get(inboxResponseFailures)["inbox:a"]).toBeDefined();
  });

  it("keeps a failed item in place instead of filing it as answered", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    const [row] = applyResponseOverlay(
      [{ id: "inbox:a", status: "open" }],
      get(inboxResponseOverlay),
      Date.now(),
      get(inboxResponseFailures),
    );
    expect(row.status).toBe("open");
    expect(row.response_failed).toBe(true);
    expect(row.response_error).toContain("could not confirm");
  });

  it("a failure outranks an optimistic overlay for the same item", () => {
    const [row] = applyResponseOverlay(
      [{ id: "inbox:a", status: "open" }],
      {
        "inbox:a": {
          status: "pending",
          response_text: "Ship it",
          outcome: "answered",
          responded_at: "t",
        },
      },
      Date.now(),
      { "inbox:a": { error: "quota exceeded" } },
    );
    expect(row.status).toBe("open");
    expect(row.response_error).toBe("quota exceeded");
  });

  it("clears the mark on a successful retry", async () => {
    client.respondInboxItem.mockRejectedValueOnce(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    expect(get(inboxResponseFailures)["inbox:a"]).toBeDefined();
    client.respondInboxItem.mockResolvedValue({});
    await retryInboxResponse("inbox:a");
    expect(get(inboxResponseFailures)["inbox:a"]).toBeUndefined();
    expect(get(inboxResponseOverlay)["inbox:a"]).toMatchObject({
      status: "committed",
    });
  });

  it("still retries A after B has been answered", async () => {
    /*
     * The blocker: one global retry slot. A failed, the row kept its error and
     * its Retry, and then answering B silently emptied the slot — so Retry on
     * A sent nothing at all while still looking like a live button.
     */
    client.respondInboxItem.mockRejectedValueOnce(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    expect(get(inboxResponseFailures)["inbox:a"]).toBeDefined();

    client.respondInboxItem.mockResolvedValue({});
    queueInboxResponse({ itemId: "inbox:b", request, message: "B" });
    await flushInboxResponse();

    const before = client.respondInboxItem.mock.calls.length;
    await retryInboxResponse("inbox:a");
    const sent = client.respondInboxItem.mock.calls.slice(before);
    expect(sent).toHaveLength(1);
    expect(sent[0][0]).toBe("inbox:a");
    expect(get(inboxResponseFailures)["inbox:a"]).toBeUndefined();
  });

  it("keeps one failure per item, and retries each on its own", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    queueInboxResponse({ itemId: "inbox:b", request, message: "B" });
    await flushInboxResponse();
    const failures = get(inboxResponseFailures);
    expect(Object.keys(failures).sort()).toEqual(["inbox:a", "inbox:b"]);

    client.respondInboxItem.mockResolvedValue({});
    await retryInboxResponse("inbox:b");
    // B is sent and cleared; A is still waiting for its own Retry.
    expect(get(inboxResponseFailures)["inbox:b"]).toBeUndefined();
    expect(get(inboxResponseFailures)["inbox:a"]).toBeDefined();

    const before = client.respondInboxItem.mock.calls.length;
    await retryInboxResponse("inbox:a");
    expect(client.respondInboxItem.mock.calls.slice(before)[0][0]).toBe(
      "inbox:a",
    );
  });

  it("does not strand a waiting response when a retry goes out", async () => {
    /*
     * Only one response can be `pending`. A retry that overwrote it would
     * leave the waiting one on a timer the queue no longer recognises, and it
     * would never be sent — losing a write to fix a different one.
     */
    client.respondInboxItem.mockRejectedValueOnce(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();

    client.respondInboxItem.mockResolvedValue({});
    queueInboxResponse({ itemId: "inbox:b", request, message: "B" });
    // B is still inside its undo window when A is retried.
    await retryInboxResponse("inbox:a");
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS * 2);

    const sentTo = client.respondInboxItem.mock.calls.map(([id]) => id);
    expect(sentTo).toContain("inbox:b");
    expect(sentTo.filter((id) => id === "inbox:b")).toHaveLength(1);
  });

  it("will not let one row's Retry resend another row's response", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    const sends = client.respondInboxItem.mock.calls.length;
    await retryInboxResponse("inbox:b");
    expect(client.respondInboxItem).toHaveBeenCalledTimes(sends);
    expect(get(inboxResponseFailures)["inbox:a"]).toBeDefined();
  });

  it("drops the mark when the reader chooses to answer again", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    dismissInboxResponseFailure("inbox:a");
    expect(get(inboxResponseFailures)["inbox:a"]).toBeUndefined();
    expect(get(inboxResponseToast)).toBeNull();
  });

  it("clears an earlier failure when the item is answered afresh", async () => {
    client.respondInboxItem.mockRejectedValue(new Error("quota exceeded"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    client.respondInboxItem.mockResolvedValue({});
    queueInboxResponse({ itemId: "inbox:a", request, message: "A again" });
    expect(get(inboxResponseFailures)["inbox:a"]).toBeUndefined();
  });

  it("retries an ambiguous failure with the same idempotency key", async () => {
    client.respondInboxItem.mockRejectedValueOnce(new Error("connection lost"));
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    const first = client.respondInboxItem.mock.calls[0][1];
    expect(first.idempotency_key).toMatch(/^[0-9a-f-]{36}$/i);
    await retryInboxResponse();
    const retry = client.respondInboxItem.mock.calls[1][1];
    expect(retry).toEqual(first);
  });

  it("files answered items as completed until core catches up", () => {
    const items = [
      { id: "inbox:a", status: "open" },
      { id: "inbox:b", status: "open" },
    ];
    const overlay = {
      "inbox:a": {
        status: "committed",
        response_text: "Ship it",
        outcome: "rejected",
        responded_at: "t",
      },
    };
    const [a, b] = applyResponseOverlay(items, overlay);
    expect(a).toMatchObject({
      status: "completed",
      response_text: "Ship it",
      outcome: "rejected",
    });
    expect(b.status).toBe("open");
  });

  it("keeps an unconfirmed response pending instead of calling it completed", () => {
    const [item] = applyResponseOverlay([{ id: "inbox:a", status: "open" }], {
      "inbox:a": {
        status: "pending",
        response_text: "Waiting for confirmation",
        responded_at: "t",
      },
    });
    expect(item).toMatchObject({
      status: "open",
      response_delivery_state: "pending",
    });
    expect(item.responded_at).toBeUndefined();
    expect(item.response_text).toBeUndefined();
  });

  it("holds one saved response when storage fails during send and retry restores persistence", async () => {
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await listLocalWork(
      '["org-queue","workspace-queue","human-queue","actor-queue"]',
      "inbox-send",
    );
    const full = vi
      .spyOn(Storage.prototype, "setItem")
      .mockImplementation(() => {
        throw new Error("quota");
      });
    try {
      await flushInboxResponse();
      await recoverInboxResponses();
      expect(client.respondInboxItem).not.toHaveBeenCalled();
      expect(get(inboxUnsentResponses)).toHaveLength(1);
      expect(get(inboxUnsentResponses)[0]).toMatchObject({
        state: "attention",
        request: { response_text: "Ship it" },
      });
    } finally {
      full.mockRestore();
    }
    await retryInboxResponse("inbox:a");
    expect(client.respondInboxItem).toHaveBeenCalledOnce();
    expect(get(inboxUnsentResponses)).toEqual([]);
  });

  it("does not resurrect a captured suggestion after its principal signs out", async () => {
    const binding = captureInboxResponseBinding();
    authenticatedAgent.set({
      agent_id: "another-human",
      actor_id: "another-actor",
    });
    expect(
      queueInboxResponse({
        itemId: "inbox:a",
        request,
        message: "Old choice",
        binding,
      }),
    ).toBe(0);
    await flushInboxResponse();
    expect(client.respondInboxItem).not.toHaveBeenCalled();
    expect(await listLocalWork(binding.identity, "inbox-send")).toEqual([]);
  });

  it("keeps a 401 response private through session loss and restores the same key after sign-in", async () => {
    const owner = { agent_id: "human-queue", actor_id: "actor-queue" };
    const binding = captureInboxResponseBinding();
    client.respondInboxItem.mockRejectedValueOnce(
      Object.assign(new Error("session expired"), { status: 401 }),
    );
    queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
    await flushInboxResponse();
    const original = client.respondInboxItem.mock.calls[0][1];
    authenticatedAgent.set(null);
    await vi.advanceTimersByTimeAsync(1);
    expect(get(inboxResponseFailures)).toEqual({});
    expect(
      (await listLocalWork(binding.identity, "inbox-send"))[0].value.request,
    ).toEqual(original);
    authenticatedAgent.set(owner);
    await vi.advanceTimersByTimeAsync(1);
    expect(get(inboxResponseFailures)["inbox:a"]).toMatchObject({
      state: "attention",
      response_text: "Ship it",
    });
    await retryInboxResponse("inbox:a");
    expect(client.respondInboxItem.mock.calls[1][1]).toEqual(original);
  });

  it("notifies the requester unless core says it cannot reach them", () => {
    expect(defaultNotifyMode({})).toBe("original");
    expect(
      defaultNotifyMode({ notification_target_status: { resolvable: false } }),
    ).toBe("none");
  });

  it("falls back to an in-tab mutex and cross-tab lease when navigator.locks, crypto.randomUUID and crypto.subtle are unavailable", async () => {
    const prevLocks = navigator.locks;
    const prevRandomUUID = globalThis.crypto.randomUUID;
    const prevSubtle = globalThis.crypto.subtle;
    Object.defineProperty(navigator, "locks", {
      configurable: true,
      value: undefined,
    });
    Object.defineProperty(globalThis.crypto, "randomUUID", {
      configurable: true,
      value: undefined,
    });
    Object.defineProperty(globalThis.crypto, "subtle", {
      configurable: true,
      value: undefined,
    });
    try {
      const order = [];
      let releaseFirst;
      const firstGate = new Promise((resolve) => {
        releaseFirst = resolve;
      });
      client.respondInboxItem.mockImplementation(async (id) => {
        order.push(`start:${id}`);
        if (id === "inbox:a") await firstGate;
        order.push(`end:${id}`);
        return { event: { id: `resp-${id}` } };
      });

      queueInboxResponse({ itemId: "inbox:a", request, message: "A" });
      const firstFlush = flushInboxResponse();
      await vi.waitFor(() => expect(order).toEqual(["start:inbox:a"]));

      queueInboxResponse({ itemId: "inbox:b", request, message: "B" });
      const secondFlush = flushInboxResponse();
      // Second send must wait for the first in-tab lock holder to finish.
      await Promise.resolve();
      expect(order).toEqual(["start:inbox:a"]);

      releaseFirst();
      await Promise.all([firstFlush, secondFlush]);
      expect(order).toEqual([
        "start:inbox:a",
        "end:inbox:a",
        "start:inbox:b",
        "end:inbox:b",
      ]);
      expect(get(inboxResponseFailures)).toEqual({});
      expect(get(inboxUnsentResponses)).toEqual([]);
    } finally {
      Object.defineProperty(navigator, "locks", {
        configurable: true,
        value: prevLocks,
      });
      Object.defineProperty(globalThis.crypto, "randomUUID", {
        configurable: true,
        value: prevRandomUUID,
      });
      Object.defineProperty(globalThis.crypto, "subtle", {
        configurable: true,
        value: prevSubtle,
      });
    }
  });
});

describe("inbox shortcuts", () => {
  it("maps triage keys", () => {
    expect(inboxShortcutAction(key("j"))).toEqual({ type: "next" });
    expect(inboxShortcutAction(key("k"))).toEqual({ type: "previous" });
    expect(inboxShortcutAction(key("3"))).toEqual({
      type: "proposal",
      index: 3,
    });
    expect(inboxShortcutAction(key("6"))).toBeNull();
    expect(inboxShortcutAction(key("r"))).toEqual({ type: "reply" });
    expect(inboxShortcutAction(key("e"))).toEqual({ type: "done" });
    expect(inboxShortcutAction(key("o"))).toEqual({ type: "open" });
    expect(inboxShortcutAction(key("?"))).toEqual({ type: "help" });
    expect(inboxShortcutAction(key("z", { metaKey: true }))).toEqual({
      type: "undo",
    });
  });

  it("stays out of the way while typing, with modifiers, or under a dialog", () => {
    const textarea = document.createElement("textarea");
    expect(isTextEntryTarget(textarea)).toBe(true);
    expect(inboxShortcutAction(key("j", { target: textarea }))).toBeNull();
    expect(inboxShortcutAction(key("1", { target: textarea }))).toBeNull();
    expect(inboxShortcutAction(key("j", { metaKey: true }))).toBeNull();
    expect(inboxShortcutAction(key("j", { altKey: true }))).toBeNull();
    expect(inboxShortcutAction(key("j"), { modalOpen: true })).toBeNull();
    expect(inboxShortcutAction(key("j"), { helpOpen: true })).toBeNull();
    expect(inboxShortcutAction(key("Escape"), { helpOpen: true })).toEqual({
      type: "close-help",
    });
    // Escape clears a highlighted suggestion, but a dialog owns it outright.
    expect(inboxShortcutAction(key("Escape"))).toEqual({
      type: "clear-choice",
    });
    expect(inboxShortcutAction(key("Escape"), { modalOpen: true })).toBeNull();
    const checkbox = document.createElement("input");
    checkbox.setAttribute("type", "checkbox");
    expect(isTextEntryTarget(checkbox)).toBe(false);
  });
});

it("collapses repeated agent edits into distinct cards on the subject", () => {
  const events = ["a", "a", "b", "b", "b"].map((card, index) => ({
    id: String(index),
    type: "card_updated",
    actor_id: "claude",
    refs: [`card:${card}`],
  }));
  expect(
    updateDigest(events, {
      actorName: () => "claude",
      isAgent: () => true,
      groupRef: "board:demo",
      titleFor: () => "Demo · Initiatives",
    }),
  ).toBe("claude reorganized Demo · Initiatives: 2 cards");
});
