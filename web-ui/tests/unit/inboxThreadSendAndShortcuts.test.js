import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { UNDO_WINDOW_MS } from "../../src/lib/inboxThreadActions.js";
import {
  KEY,
  fakeCore,
  flush,
  makeStore,
  thread,
} from "./inboxStoreFixtures.js";
import {
  createSendJournal,
  replyDraftTarget,
  sendWithRetry,
} from "../../src/lib/inboxThreadSend.js";
import {
  inboxShortcut,
  SHORTCUT_SHEET,
} from "../../src/lib/inboxThreadShortcuts.js";

function fakePersistence({ durableScope = "durable" } = {}) {
  const rows = new Map();
  const drafts = new Map();
  return {
    rows,
    drafts,
    usable: (scope) => scope === durableScope,
    saveDraft: vi.fn(async (scope, target, value, options) => {
      const k = `${scope}|${target}`;
      if (value === null) {
        if (
          options?.onlyIfMatches !== undefined &&
          drafts.has(k) &&
          String(drafts.get(k)).trim() !== String(options.onlyIfMatches).trim()
        ) {
          return;
        }
        drafts.delete(k);
      } else {
        drafts.set(k, value);
      }
    }),
    save: vi.fn(async (scope, target, value) => {
      if (value === null) rows.delete(`${scope}|${target}`);
      else rows.set(`${scope}|${target}`, { target, value });
    }),
    list: async (scope) =>
      [...rows.entries()]
        .filter(([k]) => k.startsWith(`${scope}|`))
        .map(([, v]) => v),
  };
}

const record = (key, createdAt = 1) => ({
  action: "reply",
  workspaceKey: "acme/omi",
  threadId: "t1",
  body: { body: "hi", request_key: key },
  createdAt,
});

describe("send journal", () => {
  it("persists before sending and forgets only on confirmation", async () => {
    const persistence = fakePersistence();
    const journal = createSendJournal({ persistence });
    const target = await journal.record("durable", record("k1"));
    expect(persistence.rows.size).toBe(1);
    expect(
      (await journal.pending("durable")).map((r) => r.body.request_key),
    ).toEqual(["k1"]);
    await journal.confirm("durable", target);
    expect(persistence.rows.size).toBe(0);
    expect(await journal.pending("durable")).toEqual([]);
  });

  it("recovers records written by an earlier visit", async () => {
    const persistence = fakePersistence();
    await createSendJournal({ persistence }).record(
      "durable",
      record("old", 1),
    );
    const fresh = createSendJournal({ persistence });
    expect(
      (await fresh.pending("durable")).map((r) => r.body.request_key),
    ).toEqual(["old"]);
  });

  it("keeps records in memory where no reader scope can persist", async () => {
    const persistence = fakePersistence();
    const journal = createSendJournal({ persistence });
    await journal.record("hosted", record("k2"));
    expect(persistence.save).not.toHaveBeenCalled();
    expect(journal.durable("hosted")).toBe(false);
    expect((await journal.pending("hosted")).length).toBe(1);
  });

  it("refuses to report success when durable storage fails", async () => {
    const journal = createSendJournal({
      persistence: {
        usable: () => true,
        list: async () => [],
        save: async () => Promise.reject(new Error("disk full")),
      },
    });
    await expect(journal.record("durable", record("k3"))).rejects.toThrow(
      "disk full",
    );
  });

  it("names the reply draft per workspace and thread", () => {
    expect(replyDraftTarget("acme/omi", "t1")).toBe(
      "inbox-thread:acme/omi:t1:reply",
    );
  });
});

describe("sendWithRetry", () => {
  it("retries uncertain failures with the same call and stops on success", async () => {
    let n = 0;
    const send = vi.fn(async () => {
      n += 1;
      if (n < 3) throw Object.assign(new Error("timeout"), { uncertain: true });
      return "ok";
    });
    await expect(sendWithRetry(send, { baseMs: 1 })).resolves.toBe("ok");
    expect(send).toHaveBeenCalledTimes(3);
  });

  it("never retries a definitive rejection", async () => {
    const send = vi.fn(async () => {
      throw Object.assign(new Error("bad request"), { uncertain: false });
    });
    await expect(sendWithRetry(send, { baseMs: 1 })).rejects.toThrow(
      "bad request",
    );
    expect(send).toHaveBeenCalledTimes(1);
  });

  it("gives up after the last attempt", async () => {
    const send = vi.fn(async () => {
      throw Object.assign(new Error("down"), { uncertain: true });
    });
    await expect(
      sendWithRetry(send, { attempts: 2, baseMs: 1 }),
    ).rejects.toThrow("down");
    expect(send).toHaveBeenCalledTimes(2);
  });
});

describe("inbox shortcuts", () => {
  const key = (k, extra = {}) => ({
    key: k,
    target: { tagName: "BODY" },
    ...extra,
  });
  const ctx = { hasThread: true, optionCount: 3, decisionVisible: true };

  it("maps the reading keys", () => {
    expect(inboxShortcut(key("j"), ctx)).toEqual({ action: "move", index: 1 });
    expect(inboxShortcut(key("k"), ctx)).toEqual({ action: "move", index: -1 });
    expect(inboxShortcut(key("e"), ctx)).toEqual({ action: "resolve" });
    expect(inboxShortcut(key("s"), ctx)).toEqual({ action: "snooze" });
    expect(inboxShortcut(key("r"), ctx)).toEqual({ action: "reply" });
    expect(inboxShortcut(key("c"), ctx)).toEqual({ action: "compose" });
    expect(inboxShortcut(key("w"), ctx)).toEqual({ action: "watch" });
    expect(inboxShortcut(key("/"), ctx)).toEqual({ action: "search" });
    expect(inboxShortcut(key("?"), ctx)).toEqual({ action: "shortcuts" });
  });

  it("picks only options that exist and are on screen", () => {
    expect(inboxShortcut(key("2"), ctx)).toEqual({ action: "pick", index: 1 });
    expect(inboxShortcut(key("4"), ctx)).toBeNull();
    expect(inboxShortcut(key("1"), { ...ctx, decisionVisible: false })).toEqual(
      { action: "jump-decision" },
    );
    expect(inboxShortcut(key("1"), { ...ctx, optionCount: 0 })).toBeNull();
  });

  it("stays out of the way while typing, in overlays and with modifiers", () => {
    expect(
      inboxShortcut(key("e", { target: { tagName: "TEXTAREA" } }), ctx),
    ).toBeNull();
    expect(
      inboxShortcut(
        key("e", { target: { tagName: "DIV", isContentEditable: true } }),
        ctx,
      ),
    ).toBeNull();
    expect(inboxShortcut(key("e"), { ...ctx, overlayOpen: true })).toBeNull();
    expect(inboxShortcut(key("e", { metaKey: true }), ctx)).toBeNull();
    expect(inboxShortcut(key("e"), { ...ctx, hasThread: false })).toBeNull();
  });

  it("sends with Cmd or Ctrl + Enter from the composer and submits modals", () => {
    const inComposer = { ...ctx, inComposer: true };
    expect(
      inboxShortcut(
        key("Enter", { metaKey: true, target: { tagName: "TEXTAREA" } }),
        inComposer,
      ),
    ).toEqual({
      action: "send",
    });
    expect(
      inboxShortcut(key("Enter", { ctrlKey: true }), { overlayOpen: true }),
    ).toEqual({ action: "submit-modal" });
    expect(inboxShortcut(key("Enter", { ctrlKey: true }), ctx)).toBeNull();
    expect(
      inboxShortcut(key("Escape", { target: { tagName: "INPUT" } }), ctx),
    ).toEqual({ action: "escape" });
  });

  it("documents every shortcut it binds", () => {
    expect(SHORTCUT_SHEET.map(([k]) => k)).toEqual(
      expect.arrayContaining([
        "J / K",
        "1 / 2 / 3",
        "R",
        "E",
        "S",
        "C",
        "W",
        "/",
        "?",
        "Esc",
      ]),
    );
  });
});

describe("reply device draft", () => {
  const draftKey = `durable|${replyDraftTarget("acme/omi", "t1")}`;

  it("clears and restores the composer's device draft", async () => {
    const persistence = fakePersistence();
    const journal = createSendJournal({ persistence });
    persistence.drafts.set(draftKey, "hi");
    expect(await journal.clearReplyDraft("durable", "acme/omi", "t1")).toBe(
      true,
    );
    expect(persistence.saveDraft).toHaveBeenCalledWith(
      "durable",
      replyDraftTarget("acme/omi", "t1"),
      null,
    );
    expect(persistence.drafts.has(draftKey)).toBe(false);
    await journal.restoreReplyDraft("durable", "acme/omi", "t1", "hi again");
    expect(persistence.drafts.get(draftKey)).toBe("hi again");
  });

  it("is a quiet no-op without a durable scope or a draft writer", async () => {
    const persistence = fakePersistence();
    const journal = createSendJournal({ persistence });
    expect(await journal.clearReplyDraft("hosted", "acme/omi", "t1")).toBe(
      false,
    );
    expect(persistence.saveDraft).not.toHaveBeenCalled();
    const bare = createSendJournal();
    expect(await bare.clearReplyDraft("durable", "acme/omi", "t1")).toBe(false);
  });

  it("never rejects when the draft write fails", async () => {
    const persistence = fakePersistence();
    persistence.saveDraft.mockRejectedValueOnce(new Error("signed out"));
    const journal = createSendJournal({ persistence });
    expect(await journal.clearReplyDraft("durable", "acme/omi", "t1")).toBe(
      false,
    );
  });
});

describe("held reply and its device draft", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const setup = async () => {
    const persistence = fakePersistence({ durableScope: "scope" });
    const journal = createSendJournal({ persistence });
    const core = fakeCore([thread("a"), thread("b")]);
    const store = makeStore(core, journal);
    await store.refresh();
    store.select(KEY("a"));
    await flush();
    const draft = `scope|${replyDraftTarget("acme/omi", "a")}`;
    return { persistence, core, store, draft };
  };

  it("deletes the device draft once journaled, even after the reader moves on", async () => {
    const { persistence, store, draft } = await setup();
    persistence.drafts.set(draft, "Ship it");
    const sent = store.actions.reply(KEY("a"), "Ship it");
    // The reader leaves before the journal write lands: the composer that
    // would have cleared its own draft is gone.
    store.epoch += 1;
    await flush();
    await sent;
    expect(persistence.saveDraft).toHaveBeenCalledWith(
      "scope",
      replyDraftTarget("acme/omi", "a"),
      null,
      { onlyIfMatches: "Ship it" },
    );
    expect(persistence.drafts.has(draft)).toBe(false);
  });

  it("preserves a newer device draft written before the clear runs", async () => {
    const { persistence, store, draft } = await setup();
    persistence.drafts.set(draft, "Newer text from another tab");
    const sent = store.actions.reply(KEY("a"), "Ship it");
    await flush();
    await store.actions.undo(KEY("a"));
    await sent;
    // Direct clear with mismatched expected text keeps the newer draft.
    persistence.drafts.set(draft, "Newer text from another tab");
    await store.journal.clearReplyDraft("scope", "acme/omi", "a", "Ship it");
    expect(persistence.drafts.get(draft)).toBe("Newer text from another tab");
  });

  it("Undo during the hold puts the text back in memory and on the device", async () => {
    const { persistence, core, store, draft } = await setup();
    const sent = store.actions.reply(KEY("a"), "Wait, not yet");
    await flush();
    expect(store.drafts[KEY("a")]).toBe("");
    await store.actions.undo(KEY("a"));
    await sent;
    await flush();
    expect(store.drafts[KEY("a")]).toBe("Wait, not yet");
    expect(persistence.drafts.get(draft)).toBe("Wait, not yet");
    expect(core.client.reply).not.toHaveBeenCalled();
  });

  it("drops the banner's Undo when the hold ends and never undoes a toast instead", async () => {
    const { store } = await setup();
    const toastUndo = vi.fn();
    const sent = store.actions.reply(KEY("a"), "Ship it");
    await flush();
    store.showToast("Resolved b", { undo: toastUndo });
    let release;
    store
      .workspace("acme/omi")
      .client.reply.mockImplementationOnce(
        () => new Promise((resolve) => (release = resolve)),
      );
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
    // Sending now: the hold is over and Undo is no longer offered.
    expect(store.banner).toMatchObject({ key: KEY("a"), undo: false });
    await store.actions.undo(KEY("a"));
    expect(toastUndo).not.toHaveBeenCalled();
    // Unscoped undo (e.g. InboxZero's Undo button) still runs zeroNote.inverse.
    const zeroInverse = vi.fn();
    store.zeroNote = { text: "Resolved.", undo: true, inverse: zeroInverse };
    await store.actions.undo();
    expect(zeroInverse).toHaveBeenCalledTimes(1);
    release(null);
    await sent;
  });

  it("refuses to edit an uncertain failed reply, which may already have landed", async () => {
    const { store } = await setup();
    store.pending = {
      [KEY("a")]: [
        {
          id: "k1",
          body: "Maybe sent",
          action: "reply",
          state: "failed",
          uncertain: true,
          target: "t",
          scope: "scope",
        },
      ],
    };
    store.actions.editFailed(KEY("a"), "k1");
    expect(store.pending[KEY("a")]).toHaveLength(1);
    expect(store.drafts[KEY("a")] ?? "").toBe("");
  });
});
