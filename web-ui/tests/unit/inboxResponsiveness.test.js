import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { UNDO_WINDOW_MS } from "../../src/lib/inboxThreadActions.js";
import { PREFETCH_TTL_MS } from "../../src/lib/inboxDetailPrefetch.js";
import {
  KEY,
  detailOf,
  fakeCore,
  flush,
  makeStore,
  thread,
} from "./inboxStoreFixtures.js";

const keys = (rows) => rows.map((r) => r.key);
const gets = (core) => core.client.get.mock.calls.map(([id]) => id);

/** Make the next call of `fn` wait until the test settles it. */
function hold(fn) {
  const gate = Promise.withResolvers();
  const real = fn.getMockImplementation();
  fn.mockImplementationOnce(async (...args) => {
    await gate.promise;
    return real(...args);
  });
  return gate;
}

describe("inbox responsiveness", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  describe("remembered lists", () => {
    it("paints a mailbox seen before at once and revalidates without a skeleton", async () => {
      const core = fakeCore([thread("a"), thread("w", { mailbox: "waiting" })]);
      const store = makeStore(core);
      await store.refresh();

      // First visit: nothing remembered, so it loads as before.
      const first = store.setMailbox("waiting");
      expect(store.loading).toBe(true);
      expect(store.visibleRows).toEqual([]);
      await first;
      expect(keys(store.visibleRows)).toEqual([KEY("w")]);

      // Core gains a thread while the reader is away from Inbox.
      core.threads.set("b", thread("b"));
      const gate = hold(core.client.list);
      const back = store.setMailbox("inbox");
      expect(keys(store.visibleRows)).toEqual([KEY("a")]);
      expect(store.loading).toBe(false);
      gate.resolve();
      await back;
      expect(keys(store.visibleRows).sort()).toEqual([KEY("a"), KEY("b")]);
      expect(store.loading).toBe(false);

      const again = hold(core.client.list);
      const waiting = store.setMailbox("waiting");
      expect(keys(store.visibleRows)).toEqual([KEY("w")]);
      expect(store.loading).toBe(false);
      again.resolve();
      await waiting;
    });

    it("auto-selects from the remembered list before the read returns", async () => {
      const core = fakeCore([thread("a"), thread("w", { mailbox: "waiting" })]);
      const store = makeStore(core);
      await store.refresh();
      await store.setMailbox("waiting");
      const gate = hold(core.client.list);
      const back = store.setMailbox("inbox", { autoSelect: true });
      expect(store.selectedKey).toBe(KEY("a"));
      gate.resolve();
      await back;
      expect(store.selectedKey).toBe(KEY("a"));
    });

    it("keeps a remembered list in step with a thread that moved while away", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      await store.setMailbox("waiting");
      await store.setMailbox("inbox");
      // A resolved in Inbox, then the reader looks at Waiting and comes back.
      await store.actions.resolve(KEY("a"));
      await flush();
      await store.setMailbox("waiting");
      const gate = hold(core.client.list);
      const back = store.setMailbox("inbox");
      expect(keys(store.visibleRows)).toEqual([KEY("b")]);
      gate.resolve();
      await back;
    });

    it("shows a failed revalidation's error but keeps the remembered rows", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      await store.setMailbox("waiting");
      core.client.list.mockRejectedValueOnce(new Error("Offline"));
      await store.setMailbox("inbox");
      expect(store.error).toBe("Offline");
      expect(keys(store.visibleRows)).toEqual([KEY("a")]);
    });

    it("forgets every list when the reader changes", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      await store.setMailbox("waiting");
      store.clearReader();
      const gate = hold(core.client.list);
      const back = store.setMailbox("inbox");
      expect(store.visibleRows).toEqual([]);
      expect(store.loading).toBe(true);
      gate.resolve();
      await back;
    });

    it("never repaints a thread the reader was denied", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      await store.setMailbox("waiting");
      store.deny(KEY("a"), Object.assign(new Error("Gone"), { status: 404 }));
      const gate = hold(core.client.list);
      const back = store.setMailbox("inbox");
      expect(keys(store.visibleRows)).toEqual([KEY("b")]);
      gate.resolve();
      await back;
    });
  });

  describe("optimistic moves", () => {
    it("moves a resolved row out of the list and the counts before core answers", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      const ack = Promise.withResolvers();
      core.client.resolve.mockReturnValueOnce(ack.promise);
      const resolved = store.actions.resolve(KEY("a"));
      expect(keys(store.visibleRows)).toEqual([KEY("b")]);
      expect(store.countFor("inbox")).toBe(1);
      expect(store.countFor("done")).toBe(1);
      // What core last reported is untouched until it confirms.
      expect(store.counts).toMatchObject({ inbox: 2, done: 0 });
      await flush();
      const done = thread("a", { mailbox: "done", turn: "none" });
      core.threads.set("a", done);
      ack.resolve(detailOf(done));
      await resolved;
      await flush();
      expect(keys(store.visibleRows)).toEqual([KEY("b")]);
      expect(store.countFor("inbox")).toBe(1);
      expect(store.countFor("done")).toBe(1);
      expect(store.counts).toMatchObject({ inbox: 1, done: 1 });
    });

    it("puts the row and the counts back when core rejects the change", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      core.client.snooze.mockRejectedValueOnce(new Error("Pick a later time"));
      const snoozed = store.actions.snooze("2027-01-01T00:00:00Z", KEY("a"));
      expect(keys(store.visibleRows)).toEqual([KEY("b")]);
      expect(store.countFor("snoozed")).toBe(1);
      expect(await snoozed).toBe(false);
      expect(keys(store.visibleRows).sort()).toEqual([KEY("a"), KEY("b")]);
      expect(store.countFor("inbox")).toBe(2);
      expect(store.countFor("snoozed")).toBe(0);
      expect(store.toast.text).toBe("Pick a later time");
      expect(await store.journal.pending("scope")).toEqual([]);
    });

    it("never hides a row whose change is still unconfirmed", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      core.client.resolve.mockRejectedValue(
        Object.assign(new Error("Timeout"), { uncertain: true }),
      );
      const resolved = store.actions.resolve(KEY("a"));
      expect(keys(store.visibleRows)).toEqual([KEY("b")]);
      await vi.advanceTimersByTimeAsync(6000);
      await resolved;
      expect(store.transitions[KEY("a")].retry).toBeTruthy();
      expect(keys(store.visibleRows).sort()).toEqual([KEY("a"), KEY("b")]);
      expect(store.countFor("inbox")).toBe(2);
      // The saved request stays for the retry: nothing was dropped.
      expect((await store.journal.pending("scope")).length).toBe(1);
    });

    it("marks the open thread as moved to Waiting while its reply is held, and Undo restores it", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      const sent = store.actions.reply(KEY("a"), "Ship it");
      await flush();
      expect(store.visibleRows.find((r) => r.key === KEY("a")).ghostOf).toBe(
        "waiting",
      );
      // Still counted as on screen, so the reader never flashes Inbox Zero.
      expect(keys(store.liveRows)).toContain(KEY("a"));
      expect(store.countFor("inbox")).toBe(1);
      expect(store.countFor("waiting")).toBe(1);
      expect(core.client.reply).not.toHaveBeenCalled();
      await store.actions.undo(KEY("a"));
      await sent;
      expect(
        store.visibleRows.find((r) => r.key === KEY("a")).ghostOf,
      ).toBeUndefined();
      expect(store.countFor("inbox")).toBe(2);
      expect(store.countFor("waiting")).toBe(0);
      expect(store.drafts[KEY("a")]).toBe("Ship it");
    });

    it("returns a rejected reply's thread to Inbox and keeps the text", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      core.client.reply.mockRejectedValueOnce(
        Object.assign(new Error("Too long"), { uncertain: false }),
      );
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      const sent = store.actions.reply(KEY("a"), "A long message");
      await flush();
      expect(store.countFor("inbox")).toBe(1);
      await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
      await sent;
      expect(store.pending[KEY("a")][0]).toMatchObject({
        state: "failed",
        body: "A long message",
      });
      expect(
        store.visibleRows.find((r) => r.key === KEY("a")).ghostOf,
      ).toBeUndefined();
      expect(store.countFor("inbox")).toBe(2);
      expect(store.countFor("waiting")).toBe(0);
      expect((await store.journal.pending("scope")).length).toBe(1);
    });

    it("counts a move from the list mailbox when a cached detail is older", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      core.threads.set("a", thread("a", { mailbox: "waiting" }));
      await store.setMailbox("waiting");
      expect(store.details[KEY("a")].row.mailbox).toBe("inbox");
      expect(store.rowByKey(KEY("a")).mailbox).toBe("waiting");

      const sent = store.actions.reply(KEY("a"), "ping");
      await flush();
      expect(store.countFor("inbox")).toBe(0);
      expect(store.countFor("waiting")).toBe(1);
      await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
      await sent;
      expect(store.counts).toMatchObject({ inbox: 0, waiting: 1 });

      const ack = Promise.withResolvers();
      core.client.resolve.mockReturnValueOnce(ack.promise);
      const resolved = store.actions.resolve(KEY("a"));
      expect(store.countFor("waiting")).toBe(0);
      expect(store.countFor("done")).toBe(1);
      expect(store.countFor("inbox")).toBe(0);
      const done = thread("a", { mailbox: "done", turn: "none" });
      core.threads.set("a", done);
      ack.resolve(detailOf(done));
      await resolved;
      await flush();
      expect(store.counts).toMatchObject({ inbox: 0, waiting: 0, done: 1 });
    });

    it("marks unread without putting a moved thread back", async () => {
      const core = fakeCore([thread("a", { subject: "Fresh" })]);
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      const cached = store.details[KEY("a")];
      store.details = {
        ...store.details,
        [KEY("a")]: {
          detail: {
            ...cached.detail,
            thread: {
              ...cached.detail.thread,
              subject: "Stale",
              mailbox: "inbox",
            },
          },
          row: { ...cached.row, subject: "Stale", mailbox: "inbox" },
        },
      };
      core.threads.set(
        "a",
        thread("a", { subject: "Fresh", mailbox: "waiting" }),
      );
      await store.setMailbox("waiting");
      await store.setMailbox("inbox");
      const waiting = store.setMailbox("waiting");
      await waiting;
      expect(store.visibleRows[0]).toMatchObject({
        subject: "Fresh",
        mailbox: "waiting",
      });
      await store.actions.markRead(KEY("a"), true);
      expect(store.visibleRows[0]).toMatchObject({
        subject: "Fresh",
        mailbox: "waiting",
        unread: true,
      });
      expect(store.selectedRow).toMatchObject({
        subject: "Fresh",
        mailbox: "waiting",
        unread: true,
      });
      const gate = hold(core.client.list);
      const back = store.setMailbox("inbox");
      expect(keys(store.visibleRows)).toEqual([]);
      gate.resolve();
      await back;
    });

    it("shows unread at once and puts it back when core rejects it", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      const ack = Promise.withResolvers();
      core.client.read.mockReturnValueOnce(ack.promise);
      const marked = store.actions.markRead(KEY("a"), true);
      expect(store.visibleRows[0].unread).toBe(true);
      expect(store.selectedRow.unread).toBe(true);
      ack.reject(new Error("Offline"));
      await marked;
      expect(store.visibleRows[0].unread).toBe(false);
      expect(store.selectedRow.unread).toBe(false);
      expect(store.toast.text).toBe("Could not mark as unread. Try again.");
    });

    it("keeps a newer read state when an older one fails late", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      const ack = Promise.withResolvers();
      core.client.read.mockReturnValueOnce(ack.promise);
      const unread = store.actions.markRead(KEY("a"), true);
      await store.actions.markRead(KEY("a"), false);
      ack.reject(new Error("Offline"));
      await unread;
      expect(store.visibleRows[0].unread).toBe(false);
    });
  });

  describe("detail prefetch", () => {
    it("sends one request however often a row is hovered, and opening joins it", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      const gate = hold(core.client.get);
      store.prefetchDetail(KEY("b"));
      store.prefetchDetail(KEY("b"));
      await flush();
      const opened = store.select(KEY("b"));
      // The pointer leaving after the click must not cancel the open.
      store.cancelPrefetch(KEY("b"));
      await flush();
      expect(gets(core)).toEqual(["b"]);
      gate.resolve();
      await opened;
      expect(store.detail.thread.thread_id).toBe("b");
      expect(store.detailLoading).toBe(false);
      expect(gets(core)).toEqual(["b"]);
    });

    it("opens a warmed thread with no request and no loading state", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      store.prefetchDetail(KEY("b"));
      await flush();
      void store.select(KEY("b"));
      expect(store.detail.thread.thread_id).toBe("b");
      expect(store.detailLoading).toBe(false);
      await flush();
      expect(gets(core)).toEqual(["b"]);
    });

    it("reads again once the warmed detail is older than its TTL", async () => {
      let now = 1_000_000;
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core, undefined, { now: () => now });
      await store.refresh();
      store.prefetchDetail(KEY("b"));
      await flush();
      now += PREFETCH_TTL_MS + 1;
      await store.select(KEY("b"));
      expect(gets(core)).toEqual(["b", "b"]);
    });

    it("aborts the request when the pointer leaves before a click", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      let signal;
      core.client.get.mockImplementationOnce((id, options) => {
        signal = options.signal;
        return new Promise(() => {});
      });
      store.prefetchDetail(KEY("b"));
      await flush();
      store.cancelPrefetch(KEY("b"));
      expect(signal.aborted).toBe(true);
      expect(store.details[KEY("b")]).toBeUndefined();
      await store.select(KEY("b"));
      expect(gets(core)).toEqual(["b", "b"]);
      expect(store.detail.thread.thread_id).toBe("b");
    });

    it("falls back to its own read when the warm-up fails", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      const failing = Promise.withResolvers();
      core.client.get.mockReturnValueOnce(failing.promise);
      store.prefetchDetail(KEY("b"));
      await flush();
      const opened = store.select(KEY("b"));
      failing.reject(new Error("Offline"));
      await opened;
      expect(store.detail.thread.thread_id).toBe("b");
      expect(store.detailError).toBe("");
      expect(gets(core)).toEqual(["b", "b"]);
    });

    it("does not apply a prefetch that started before a workspace change", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      let release;
      core.client.get.mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            release = () =>
              resolve(
                detailOf(thread("b", { subject: "Stale", mailbox: "inbox" })),
              );
          }),
      );
      store.prefetchDetail(KEY("b"));
      await flush();
      core.threads.set("b", thread("b", { mailbox: "done", subject: "Moved" }));
      store.invalidate([{ id: "moved-b" }]);
      await flush();
      await flush();
      expect(keys(store.visibleRows)).toEqual([KEY("a")]);
      const opened = store.select(KEY("b"));
      release();
      await opened;
      await flush();
      expect(keys(store.visibleRows)).toEqual([KEY("a")]);
      expect(store.detail.thread).toMatchObject({
        mailbox: "done",
        subject: "Moved",
      });
    });

    it("stops trusting warmed details when someone else changes the workspace", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      store.prefetchDetail(KEY("b"));
      await flush();
      store.invalidate([{ id: "event-from-elsewhere" }]);
      await flush();
      await store.select(KEY("b"));
      expect(gets(core)).toEqual(["b", "b"]);
    });

    it("drops a warm-up that a write overtook", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      const stale = Promise.withResolvers();
      core.client.get.mockReturnValueOnce(stale.promise);
      store.prefetchDetail(KEY("b"));
      await flush();
      await store.actions.resolve(KEY("b"));
      stale.resolve(detailOf(thread("b")));
      await flush();
      expect(store.rowByKey(KEY("b")).mailbox).toBe("done");
    });

    it("never warms the open thread, an unknown workspace, or a disposed store", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      store.prefetchDetail(KEY("a"));
      store.prefetchDetail("other/ws|a");
      store.prefetchDetail("");
      await flush();
      expect(gets(core)).toEqual(["a"]);
      store.dispose();
      store.prefetchDetail(KEY("a"));
      await flush();
      expect(gets(core)).toEqual(["a"]);
    });

    it("warms the next two rows in the direction of J and K", async () => {
      const core = fakeCore(["a", "b", "c", "d", "e"].map((id) => thread(id)));
      const store = makeStore(core);
      await store.refresh();
      await store.select(KEY("a"));
      store.move(1);
      await flush();
      await flush();
      expect(store.selectedKey).toBe(KEY("b"));
      expect(gets(core)).toEqual(["a", "b", "c", "d"]);
      // C is already warm: opening it costs nothing, and E is warmed next.
      store.move(1);
      await flush();
      await flush();
      expect(store.detail.thread.thread_id).toBe("c");
      expect(gets(core)).toEqual(["a", "b", "c", "d", "e"]);
    });
  });

  describe("live events", () => {
    it("answers a burst of events with one quiet list read", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      core.client.list.mockClear();
      for (const id of ["e1", "e2", "e3", "e4"]) store.invalidate([{ id }]);
      expect(store.loading).toBe(false);
      await flush();
      await flush();
      expect(core.client.list).toHaveBeenCalledTimes(1);
    });

    it("shares one trailing read between events that arrive during a read", async () => {
      const core = fakeCore([thread("a")]);
      const store = makeStore(core);
      await store.refresh();
      core.client.list.mockClear();
      const gate = hold(core.client.list);
      store.invalidate([{ id: "e1" }]);
      await flush();
      for (const id of ["e2", "e3", "e4"]) store.invalidate([{ id }]);
      await flush();
      expect(core.client.list).toHaveBeenCalledTimes(1);
      gate.resolve();
      await flush();
      await flush();
      await flush();
      expect(core.client.list).toHaveBeenCalledTimes(2);
    });

    it("patches the row from the event's reread without a list skeleton", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      core.threads.set("a", thread("a", { subject: "Renamed" }));
      store.invalidate([{ id: "e1" }]);
      expect(store.loading).toBe(false);
      await flush();
      await flush();
      expect(store.rowByKey(KEY("a")).subject).toBe("Renamed");
      expect(store.loading).toBe(false);
    });

    it("drops a cached row from remembered lists when hover prefetch gets 403", async () => {
      const core = fakeCore([thread("a"), thread("b")]);
      const store = makeStore(core);
      await store.refresh();
      core.client.get.mockRejectedValueOnce(
        Object.assign(new Error("Forbidden"), { status: 403 }),
      );
      store.prefetchDetail(KEY("b"));
      await flush();
      await flush();
      expect(store.rows.map((r) => r.key)).toEqual([KEY("a")]);
      // Switching away and back must not repaint the denied row from snapshot.
      await store.setMailbox("done");
      const listGate = hold(core.client.list);
      void store.setMailbox("inbox");
      expect(store.rows.map((r) => r.key)).toEqual([KEY("a")]);
      listGate.resolve();
      await flush();
    });
  });
});
