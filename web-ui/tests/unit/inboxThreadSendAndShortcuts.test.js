import { describe, expect, it, vi } from "vitest";
import {
  createSendJournal,
  replyDraftTarget,
  sendWithRetry,
} from "../../src/lib/inboxThreadSend.js";
import {
  inboxShortcut,
  SHORTCUT_SHEET,
} from "../../src/lib/inboxThreadShortcuts.js";

function fakePersistence() {
  const rows = new Map();
  return {
    rows,
    usable: (scope) => scope === "durable",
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
