/**
 * Warms Inbox thread details before they are opened: the row under the
 * pointer, the focused row, and the next rows in the J/K direction.
 *
 * - One request per thread at a time: a second ask joins the first.
 * - At most `concurrency` requests run together; the rest wait in a short
 *   queue whose oldest unclaimed entry is dropped when it overflows.
 * - Leaving a row cancels its request through an AbortController, unless
 *   the reader has already opened that thread (`claim`).
 * - A detail counts as fresh for `ttlMs`. `invalidate()` ends that early
 *   when the workspace reports a change.
 *
 * `load(key, signal)` reads and applies one detail. It must reject when the
 * result is stale or aborted, so nothing stale is ever marked fresh.
 */
export const PREFETCH_CONCURRENCY = 2;
export const PREFETCH_MAX_QUEUED = 6;
export const PREFETCH_TTL_MS = 15_000;
const MAX_TRACKED = 200;

export function createDetailPrefetcher({
  load,
  concurrency = PREFETCH_CONCURRENCY,
  maxQueued = PREFETCH_MAX_QUEUED,
  ttlMs = PREFETCH_TTL_MS,
  now = () => Date.now(),
}) {
  /** @type {Map<string, any>} */
  const jobs = new Map();
  /** @type {string[]} */
  const queue = [];
  const freshAt = new Map();
  let running = 0;
  let era = 0;

  function fresh(key) {
    const at = freshAt.get(key);
    return at !== undefined && now() - at <= ttlMs;
  }

  function mark(key) {
    freshAt.delete(key);
    freshAt.set(key, now());
    while (freshAt.size > MAX_TRACKED)
      freshAt.delete(freshAt.keys().next().value);
  }

  function aborted() {
    return Object.assign(new Error("Prefetch cancelled."), {
      name: "AbortError",
    });
  }

  function drop(job) {
    if (jobs.get(job.key) === job) jobs.delete(job.key);
    const queued = queue.indexOf(job.key);
    if (queued >= 0) queue.splice(queued, 1);
    job.abort.abort();
    if (!job.started) job.reject(aborted());
  }

  function start(job) {
    job.started = true;
    running += 1;
    const startedIn = era;
    Promise.resolve()
      .then(() => load(job.key, job.abort.signal))
      .then(
        (detail) => {
          if (job.abort.signal.aborted) throw aborted();
          if (detail && startedIn === era) mark(job.key);
          job.resolve(detail ?? null);
        },
        (error) => job.reject(error),
      )
      .finally(() => {
        running -= 1;
        if (jobs.get(job.key) === job) jobs.delete(job.key);
        pump();
      });
  }

  function pump() {
    while (running < concurrency && queue.length) {
      const job = jobs.get(queue.shift());
      if (job && !job.started) start(job);
    }
  }

  return {
    fresh,
    mark,

    /** Number of requests on the wire, for tests and diagnostics. */
    get running() {
      return running;
    },

    /**
     * Bumped when every detail stops counting as fresh. A read captures this
     * and rejects if the workspace changes before the body is applied.
     */
    get era() {
      return era;
    },

    /**
     * Ask for `key`. Resolves with the detail, or null when a fresh one is
     * already held; rejects when the request fails or is cancelled.
     * @returns {Promise<any>}
     */
    prefetch(key) {
      if (!key || fresh(key)) return Promise.resolve(null);
      const current = jobs.get(key);
      if (current) return current.promise;
      const job = { key, abort: new AbortController(), started: false };
      job.promise = new Promise((resolve, reject) => {
        job.resolve = resolve;
        job.reject = reject;
      });
      // Callers may ignore the result; a cancelled warm-up is not an error.
      job.promise.catch(() => {});
      jobs.set(key, job);
      queue.push(key);
      while (queue.length > maxQueued) {
        const oldest = queue.find((k) => !jobs.get(k)?.claimed);
        if (!oldest) break;
        drop(jobs.get(oldest));
      }
      pump();
      return job.promise;
    },

    /**
     * The reader opened `key`: take over its request so it is neither
     * cancelled nor repeated. A queued one starts now, ahead of the cap.
     * @returns {Promise<any> | null} null when nothing is in flight
     */
    claim(key) {
      const job = jobs.get(key);
      if (!job || job.abort.signal.aborted) return null;
      job.claimed = true;
      if (!job.started) {
        const queued = queue.indexOf(key);
        if (queued >= 0) queue.splice(queued, 1);
        start(job);
      }
      return job.promise;
    },

    /** The pointer left `key` before it was opened. */
    cancel(key) {
      const job = jobs.get(key);
      if (job && !job.claimed) drop(job);
    },

    /**
     * Stop treating details as fresh: one thread (a write is starting) or
     * all of them (the workspace changed). Requests already on the wire for
     * all threads still land, but are not marked fresh.
     */
    invalidate(key) {
      if (key === undefined) {
        era += 1;
        freshAt.clear();
        return;
      }
      freshAt.delete(key);
      const job = jobs.get(key);
      if (job) drop(job);
    },

    clear() {
      era += 1;
      freshAt.clear();
      for (const job of [...jobs.values()]) drop(job);
    },
  };
}
