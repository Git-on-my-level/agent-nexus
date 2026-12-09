import { describe, expect, it } from "vitest";
import {
  createInboxListCache,
  listQueryKey,
} from "../../src/lib/inboxListCache.js";

const NONE = { unread: false, proposal: false, blocked: false };
const key = (mailbox, extra = {}) =>
  listQueryKey({ scope: "all", mailbox, q: "", filters: NONE, ...extra });
const row = (id, extra = {}) => ({
  key: `ws|${id}`,
  workspaceKey: "ws",
  mailbox: "inbox",
  ...extra,
});

describe("inbox list cache", () => {
  it("returns the rows last seen for a query and misses on any other", () => {
    const cache = createInboxListCache({ now: () => 1000 });
    cache.set(key("inbox"), [row("a")], 900);
    expect(cache.get(key("inbox"))).toEqual({ rows: [row("a")], at: 900 });
    expect(cache.get(key("waiting"))).toBeNull();
    expect(cache.get(key("inbox", { q: "ship" }))).toBeNull();
    expect(cache.get(key("inbox", { scope: "ws" }))).toBeNull();
  });

  it("treats a search with surrounding spaces as the same query", () => {
    expect(key("inbox", { q: " ship " })).toBe(key("inbox", { q: "ship" }));
  });

  it("forgets a list older than its maximum age", () => {
    let now = 0;
    const cache = createInboxListCache({ maxAgeMs: 100, now: () => now });
    cache.set(key("inbox"), [row("a")]);
    now = 100;
    expect(cache.get(key("inbox"))).not.toBeNull();
    now = 101;
    expect(cache.get(key("inbox"))).toBeNull();
    expect(cache.size).toBe(0);
  });

  it("evicts the least recently used list past its cap", () => {
    const cache = createInboxListCache({ max: 2, now: () => 0 });
    cache.set(key("inbox"), []);
    cache.set(key("waiting"), []);
    cache.get(key("inbox"));
    cache.set(key("done"), []);
    expect(cache.get(key("waiting"))).toBeNull();
    expect(cache.get(key("inbox"))).not.toBeNull();
    expect(cache.get(key("done"))).not.toBeNull();
  });

  it("moves a thread between remembered lists when its mailbox changes", () => {
    const cache = createInboxListCache({ now: () => 0 });
    cache.set(key("inbox"), [row("a"), row("b")]);
    cache.set(key("waiting"), []);
    cache.set(key("waiting", { q: "ship" }), []);
    cache.set(key("waiting", { scope: "other" }), []);
    cache.apply(row("a", { mailbox: "waiting", subject: "S" }));
    expect(cache.get(key("inbox")).rows.map((r) => r.key)).toEqual(["ws|b"]);
    expect(cache.get(key("waiting")).rows).toEqual([
      row("a", { mailbox: "waiting", subject: "S" }),
    ]);
    // A filtered list cannot tell whether the thread matches: left to its read.
    expect(cache.get(key("waiting", { q: "ship" })).rows).toEqual([]);
    expect(cache.get(key("waiting", { scope: "other" })).rows).toEqual([]);
  });

  it("updates a thread in place where it still belongs", () => {
    const cache = createInboxListCache({ now: () => 0 });
    cache.set(key("inbox"), [row("a", { extra: 1 })]);
    cache.apply(row("a", { subject: "New" }));
    expect(cache.get(key("inbox")).rows).toEqual([
      row("a", { extra: 1, subject: "New" }),
    ]);
    cache.patch("ws|a", { unread: true });
    expect(cache.get(key("inbox")).rows[0].unread).toBe(true);
  });

  it("removes a denied thread from every list and clears with the reader", () => {
    const cache = createInboxListCache({ now: () => 0 });
    cache.set(key("inbox"), [row("a"), row("b")]);
    cache.set(key("inbox", { q: "x" }), [row("a")]);
    cache.remove("ws|a");
    expect(cache.get(key("inbox")).rows.map((r) => r.key)).toEqual(["ws|b"]);
    expect(cache.get(key("inbox", { q: "x" })).rows).toEqual([]);
    cache.clear();
    expect(cache.get(key("inbox"))).toBeNull();
  });
});
