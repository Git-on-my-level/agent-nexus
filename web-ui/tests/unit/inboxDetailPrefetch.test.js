import { describe, expect, it, vi } from "vitest";
import { createDetailPrefetcher } from "../../src/lib/inboxDetailPrefetch.js";

const tick = async () => {
  for (let i = 0; i < 6; i += 1) await Promise.resolve();
};

/** A loader whose requests settle only when the test says so. */
function manualLoader() {
  const requests = new Map();
  const load = vi.fn((key, signal) => {
    const request = Promise.withResolvers();
    signal.addEventListener("abort", () =>
      request.reject(
        Object.assign(new Error("aborted"), { name: "AbortError" }),
      ),
    );
    requests.set(key, { ...request, signal });
    return request.promise;
  });
  return { load, requests };
}

describe("inbox detail prefetcher", () => {
  it("shares one request between repeated asks for the same thread", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load });
    const first = prefetcher.prefetch("a");
    const second = prefetcher.prefetch("a");
    await tick();
    expect(second).toBe(first);
    expect(load).toHaveBeenCalledTimes(1);
    requests.get("a").resolve({ id: "a" });
    await expect(first).resolves.toEqual({ id: "a" });
  });

  it("skips a thread whose detail is still fresh, and reads again after the TTL", async () => {
    let now = 0;
    const load = vi.fn(async (key) => ({ id: key }));
    const prefetcher = createDetailPrefetcher({
      load,
      ttlMs: 100,
      now: () => now,
    });
    await prefetcher.prefetch("a");
    expect(prefetcher.fresh("a")).toBe(true);
    now = 100;
    await expect(prefetcher.prefetch("a")).resolves.toBeNull();
    expect(load).toHaveBeenCalledTimes(1);
    now = 101;
    expect(prefetcher.fresh("a")).toBe(false);
    await prefetcher.prefetch("a");
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("never runs more than the concurrency cap at once", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load, concurrency: 2 });
    for (const key of ["a", "b", "c", "d"]) void prefetcher.prefetch(key);
    await tick();
    expect(load.mock.calls.map(([key]) => key)).toEqual(["a", "b"]);
    expect(prefetcher.running).toBe(2);
    requests.get("a").resolve({});
    await tick();
    expect(load.mock.calls.map(([key]) => key)).toEqual(["a", "b", "c"]);
    expect(prefetcher.running).toBe(2);
  });

  it("drops the oldest waiting thread when the queue overflows", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({
      load,
      concurrency: 1,
      maxQueued: 2,
    });
    void prefetcher.prefetch("a");
    const dropped = prefetcher.prefetch("b");
    void prefetcher.prefetch("c");
    void prefetcher.prefetch("d");
    await expect(dropped).rejects.toMatchObject({ name: "AbortError" });
    requests.get("a").resolve({});
    await tick();
    requests.get("c").resolve({});
    await tick();
    expect(load.mock.calls.map(([key]) => key)).toEqual(["a", "c", "d"]);
  });

  it("aborts a request when the pointer leaves, and never marks it fresh", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load });
    const warmed = prefetcher.prefetch("a");
    await tick();
    prefetcher.cancel("a");
    expect(requests.get("a").signal.aborted).toBe(true);
    await expect(warmed).rejects.toMatchObject({ name: "AbortError" });
    expect(prefetcher.fresh("a")).toBe(false);
    expect(prefetcher.running).toBe(0);
    // A later ask starts over rather than joining the cancelled request.
    void prefetcher.prefetch("a");
    await tick();
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("cancels a waiting thread without ever sending it", async () => {
    const { load } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load, concurrency: 1 });
    void prefetcher.prefetch("a");
    const waiting = prefetcher.prefetch("b");
    prefetcher.cancel("b");
    await expect(waiting).rejects.toMatchObject({ name: "AbortError" });
    await tick();
    expect(load.mock.calls.map(([key]) => key)).toEqual(["a"]);
  });

  it("keeps a claimed request alive through a cancel and starts it ahead of the cap", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load, concurrency: 1 });
    void prefetcher.prefetch("a");
    void prefetcher.prefetch("b");
    await tick();
    expect(load).toHaveBeenCalledTimes(1);
    const opened = prefetcher.claim("b");
    await tick();
    expect(load.mock.calls.map(([key]) => key)).toEqual(["a", "b"]);
    prefetcher.cancel("b");
    expect(requests.get("b").signal.aborted).toBe(false);
    requests.get("b").resolve({ id: "b" });
    await expect(opened).resolves.toEqual({ id: "b" });
    expect(prefetcher.claim("missing")).toBeNull();
  });

  it("stops trusting every detail when the workspace changes", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load });
    prefetcher.mark("a");
    const inFlight = prefetcher.prefetch("b");
    await tick();
    const era = prefetcher.era;
    prefetcher.invalidate();
    expect(prefetcher.era).toBe(era + 1);
    expect(prefetcher.fresh("a")).toBe(false);
    // The request already sent still lands, but predates the change.
    requests.get("b").resolve({ id: "b" });
    await expect(inFlight).resolves.toEqual({ id: "b" });
    expect(prefetcher.fresh("b")).toBe(false);
  });

  it("invalidating one thread aborts its request and its freshness only", async () => {
    const { load, requests } = manualLoader();
    const prefetcher = createDetailPrefetcher({ load });
    prefetcher.mark("a");
    prefetcher.mark("b");
    const warming = prefetcher.prefetch("c");
    await tick();
    prefetcher.invalidate("a");
    prefetcher.invalidate("c");
    expect(prefetcher.fresh("a")).toBe(false);
    expect(prefetcher.fresh("b")).toBe(true);
    expect(requests.get("c").signal.aborted).toBe(true);
    await expect(warming).rejects.toMatchObject({ name: "AbortError" });
  });

  it("does not mark a failed read fresh, and clears everything with the reader", async () => {
    const load = vi.fn(async () => {
      throw new Error("offline");
    });
    const prefetcher = createDetailPrefetcher({ load });
    await expect(prefetcher.prefetch("a")).rejects.toThrow("offline");
    expect(prefetcher.fresh("a")).toBe(false);
    prefetcher.mark("b");
    prefetcher.clear();
    expect(prefetcher.fresh("b")).toBe(false);
  });
});
