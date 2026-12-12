/**
 * Bounded retry for a thread read in a workspace that is only serving its
 * cached list (slow to answer, starting up, briefly unreachable). Transient
 * failures retry on a fixed backoff while the same thread stays selected;
 * anything definitive (403, 404) fails at once. Pure scheduling: the store
 * owns the read itself.
 */

/** Waits before each retry; the read after the last one is final. */
export const DETAIL_RETRY_DELAYS_MS = Object.freeze([3000, 8000, 20000]);

const TRANSIENT_STATUSES = new Set([502, 503, 504]);

/**
 * A failure worth retrying: no HTTP status (the network dropped) or a
 * gateway/unavailable status. Aborts and definitive answers are not.
 * @param {any} error
 */
export function isTransientReadError(error) {
  if (!error || error.name === "AbortError") return false;
  const status = Number(error.status ?? error.coreHttpStatus) || 0;
  return status === 0 || TRANSIENT_STATUSES.has(status);
}

/**
 * @param {{
 *   onRetrying: (retrying: boolean) => void,
 *   delays?: readonly number[],
 *   schedule?: (fn: () => void, ms: number) => any,
 *   cancel?: (handle: any) => void,
 * }} opts
 */
export function createDetailRetry({
  onRetrying,
  delays = DETAIL_RETRY_DELAYS_MS,
  schedule = (fn, ms) => setTimeout(fn, ms),
  cancel = (handle) => clearTimeout(handle),
}) {
  let key = "";
  let attempt = 0;
  let timer = null;

  function stop() {
    if (timer !== null) cancel(timer);
    timer = null;
    const was = Boolean(key);
    key = "";
    attempt = 0;
    if (was) onRetrying(false);
  }

  return {
    /**
     * After a failed read of `readKey`: schedule `run` and return true when
     * the failure is transient, the workspace is cached and retries remain.
     * Returns false (and stops) when the caller should show the error.
     * @param {string} readKey
     * @param {any} error
     * @param {{ source?: string, run: () => void }} opts `source` is the
     *   workspace's list source; only `"cached"` retries.
     */
    failed(readKey, error, { source, run }) {
      if (readKey !== key) stop();
      if (
        source !== "cached" ||
        !isTransientReadError(error) ||
        attempt >= delays.length
      ) {
        stop();
        return false;
      }
      key = readKey;
      const wait = delays[attempt++];
      if (timer !== null) cancel(timer);
      timer = schedule(() => {
        timer = null;
        if (key === readKey) run();
      }, wait);
      onRetrying(true);
      return true;
    },
    /** A read of `readKey` landed: nothing left to retry. */
    succeeded(readKey) {
      if (readKey === key) stop();
    },
    /** Another thread (or none) is selected: drop retries for any other. */
    keepOnly(readKey) {
      if (key && readKey !== key) stop();
    },
    stop,
    get key() {
      return key;
    },
  };
}
