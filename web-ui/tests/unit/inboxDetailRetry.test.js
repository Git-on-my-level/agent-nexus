import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  DETAIL_RETRY_DELAYS_MS,
  isTransientReadError,
} from "../../src/lib/inboxDetailRetry.js";
import { KEY, WS, inboxHarness } from "./inboxHarness.js";

const fail = (status) =>
  Object.assign(new Error(`HTTP ${status}`), {
    status,
    coreHttpStatus: status,
  });

async function settle() {
  for (let i = 0; i < 5; i++) await Promise.resolve();
}

function cachedStore(source = "cached") {
  const h = inboxHarness();
  h.store.perWorkspace = { [WS]: { source, agents: [] } };
  return h;
}

describe("isTransientReadError", () => {
  it("retries network drops and gateway statuses only", () => {
    expect(isTransientReadError(new TypeError("Failed to fetch"))).toBe(true);
    for (const s of [502, 503, 504])
      expect(isTransientReadError(fail(s))).toBe(true);
    for (const s of [400, 401, 403, 404, 500])
      expect(isTransientReadError(fail(s))).toBe(false);
    const abort = Object.assign(new Error("aborted"), { name: "AbortError" });
    expect(isTransientReadError(abort)).toBe(false);
  });
});

describe("thread read in a cached workspace", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("retries a 503 at 3s, 8s and 20s, then shows the error", async () => {
    const { store, client } = cachedStore();
    client.get.mockRejectedValue(fail(503));
    store.select(KEY("a"));
    await settle();
    expect(client.get).toHaveBeenCalledTimes(1);
    expect(store.detailRetrying).toBe(true);
    expect(store.detailError).toBe("");

    for (const [i, wait] of DETAIL_RETRY_DELAYS_MS.entries()) {
      await vi.advanceTimersByTimeAsync(wait - 1);
      expect(client.get).toHaveBeenCalledTimes(i + 1);
      await vi.advanceTimersByTimeAsync(1);
      await settle();
      expect(client.get).toHaveBeenCalledTimes(i + 2);
    }
    expect(store.detailRetrying).toBe(false);
    expect(store.detailError).toBe("HTTP 503");
    await vi.advanceTimersByTimeAsync(60_000);
    expect(client.get).toHaveBeenCalledTimes(4);
  });

  it("lands the thread when a retry succeeds", async () => {
    const { store, client } = cachedStore();
    client.get
      .mockRejectedValueOnce(fail(503))
      .mockResolvedValueOnce({ thread: { thread_id: "a" }, entries: [] });
    store.select(KEY("a"));
    await settle();
    await vi.advanceTimersByTimeAsync(3000);
    await settle();
    expect(store.detailRetrying).toBe(false);
    expect(store.detail?.thread?.thread_id).toBe("a");
  });

  it("cancels pending retries when another thread is selected", async () => {
    const { store, client } = cachedStore();
    client.get.mockImplementation(async (id) => {
      if (id === "a") throw fail(503);
      return { thread: { thread_id: id }, entries: [] };
    });
    store.select(KEY("a"));
    await settle();
    expect(store.detailRetrying).toBe(true);
    store.select(KEY("b"));
    await settle();
    expect(store.detailRetrying).toBe(false);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(client.get.mock.calls.map(([id]) => id)).toEqual(["a", "b"]);
  });

  it("cancels pending retries when the reader is torn down", async () => {
    const { store, client } = cachedStore();
    client.get.mockRejectedValue(fail(504));
    store.select(KEY("a"));
    await settle();
    store.dispose();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(client.get).toHaveBeenCalledTimes(1);
    expect(store.detailRetrying).toBe(false);
  });

  it("never retries a 404 or 403", async () => {
    for (const status of [404, 403]) {
      const { store, client } = cachedStore();
      client.get.mockRejectedValue(fail(status));
      store.select(KEY("a"));
      await settle();
      expect(store.detailRetrying).toBe(false);
      await vi.advanceTimersByTimeAsync(60_000);
      expect(client.get).toHaveBeenCalledTimes(1);
    }
  });

  it("does not retry in a live workspace", async () => {
    const { store, client } = cachedStore("live");
    client.get.mockRejectedValue(fail(503));
    store.select(KEY("a"));
    await settle();
    expect(store.detailRetrying).toBe(false);
    expect(store.detailError).toBe("HTTP 503");
    await vi.advanceTimersByTimeAsync(60_000);
    expect(client.get).toHaveBeenCalledTimes(1);
  });
});
