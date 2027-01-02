import { expect, it } from "vitest";
import {
  KEY,
  detailOf,
  fakeCore,
  flush,
  makeStore,
  thread,
} from "./inboxStoreFixtures.js";

it("joins identical list reads and reconciles an event burst once after the read", async () => {
  const core = fakeCore([thread("new")]);
  const store = makeStore(core);
  const first = Promise.withResolvers();
  core.client.list.mockReturnValueOnce(first.promise);

  const read = store.refresh({ quiet: true });
  expect(store.refresh()).toBe(read);
  expect(store.loading).toBe(true);
  store.invalidate([{ id: "one" }]);
  store.invalidate([{ id: "two" }]);
  await flush();
  expect(core.client.list).toHaveBeenCalledTimes(1);

  first.resolve({ threads: [thread("old")] });
  await read;
  await flush();
  expect(core.client.list).toHaveBeenCalledTimes(2);
  expect(store.rows.map((row) => row.key)).toEqual([KEY("new")]);
});

it("shares a warm read with selection and rejects its stale result after a write", async () => {
  const core = fakeCore([thread("a")]);
  const store = makeStore(core);
  const key = KEY("a");
  const warm = Promise.withResolvers();
  core.client.get.mockReturnValueOnce(warm.promise).mockResolvedValueOnce(
    detailOf(thread("a", { subject: "Stale fallback" })),
  );
  store.prefetchDetail(key);
  await flush();
  const selected = store.select(key);
  store.cancelPrefetch(key);
  expect(store.loadDetail(key)).toBe(selected);
  expect(core.client.get).toHaveBeenCalledTimes(1);

  const epoch = store.beginWrite(key);
  const updated = thread("a", { subject: "Updated" });
  core.threads.set("a", updated);
  store.applyMutation(key, detailOf(updated, [{ id: "ours" }]));
  store.invalidate([{ id: "ours" }]);
  warm.resolve(detailOf(thread("a")));
  await selected;
  expect(store.detail.thread.subject).toBe("Updated");
  expect(core.client.list).not.toHaveBeenCalled();
  // The mutation's echo should trigger no further detail read.
  core.client.get.mockClear();
  store.finishWrite(epoch);
  await flush();
  expect(core.client.list).toHaveBeenCalledTimes(1);
  expect(core.client.get).not.toHaveBeenCalled();
});

it("paints a remembered mailbox immediately and revalidates its selection", async () => {
  const core = fakeCore([thread("a"), thread("b", { mailbox: "waiting" })]);
  const store = makeStore(core);
  await store.refresh();
  await store.setMailbox("waiting", { autoSelect: true });
  expect(store.selectedKey).toBe(KEY("b"));

  const next = Promise.withResolvers();
  core.client.list.mockReturnValueOnce(next.promise);
  const switching = store.setMailbox("inbox", { autoSelect: true });
  expect(store.selectedKey).toBe(KEY("a"));
  expect(store.loading).toBe(false);
  next.resolve({ threads: [thread("c")] });
  await switching;
  expect(store.selectedKey).toBe(KEY("c"));
});

it("discards late list and detail results when the reader changes", async () => {
  const core = fakeCore([thread("a")]);
  const store = makeStore(core);
  const list = Promise.withResolvers();
  const detail = Promise.withResolvers();
  core.client.list.mockReturnValueOnce(list.promise);
  core.client.get.mockReturnValueOnce(detail.promise);
  const reads = [store.refresh(), store.select(KEY("a"))];
  store.setSource(makeStore(fakeCore([thread("b")])).source);
  await store.refresh();

  list.resolve({ threads: [thread("a")] });
  detail.resolve(detailOf(thread("a")));
  await Promise.all(reads);
  expect(store.rows.map((row) => row.key)).toEqual([KEY("b")]);
  expect(store.selectedKey).toBe("");
  expect(store.details).toEqual({});
});

it("loads earlier truncated entries via entriesBefore and merges them in order", async () => {
  const core = fakeCore([thread("a")]);
  const store = makeStore(core);
  const key = KEY("a");
  const base = thread("a");
  core.client.get.mockResolvedValueOnce({
    ...detailOf(base, [
      { id: "a:0", kind: "proposal", title: "Root" },
      { id: "a:21", kind: "note", body: "n-21" },
      { id: "a:22", kind: "note", body: "n-22" },
    ]),
    entries_truncated: true,
  });
  await store.select(key);
  expect(store.detail.entries_truncated).toBe(true);

  core.client.get.mockResolvedValueOnce({
    ...detailOf(base, [
      { id: "a:0", kind: "proposal", title: "Root" },
      { id: "a:1", kind: "note", body: "n-1" },
      { id: "a:20", kind: "note", body: "n-20" },
    ]),
    entries_truncated: false,
  });
  const ok = await store.loadEarlierEntries(key);
  expect(ok).toBe(true);
  expect(core.client.get).toHaveBeenLastCalledWith("a", { entriesBefore: 22 });
  expect(store.detail.entries.map((e) => e.id)).toEqual([
    "a:0",
    "a:1",
    "a:20",
    "a:21",
    "a:22",
  ]);
  expect(store.detail.entries_truncated).toBe(false);
  expect(store.expanded[key]).toBe(true);
});
