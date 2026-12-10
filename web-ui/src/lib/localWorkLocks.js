import { randomUUID } from "./replayPolicy.js";

const LOCK_LEASE_TTL_MS = 30_000;
const LOCK_POLL_MS = 40;

/**
 * Coordinate mutation sends for a scope. Web Locks serialize across tabs on
 * secure origins; on plain-HTTP origins, the localStorage/BroadcastChannel
 * lease is a best-effort optimization only (localStorage cannot provide an
 * atomic cross-tab mutex). Duplicate sends across tabs are harmless because
 * every outbox item generates its idempotency key (request_key / replay_key)
 * once when enqueued and persists it with the item, so concurrent sends carry
 * the same key and produce at most one server effect. When storage is
 * unavailable, in-tab serialization and confirmation tracking ensure each tab
 * sends an item at most once with its persisted key.
 */
export function createMutationSendLocker({
  tabId = randomUUID(),
  storage = () =>
    typeof localStorage !== "undefined" ? localStorage : undefined,
  channel: customChannel,
  defaultChannel = null,
  locks = () => globalThis.navigator?.locks,
  now = () => Date.now(),
  leaseTtlMs = LOCK_LEASE_TTL_MS,
  heartbeatIntervalMs = Math.min(
    10_000,
    Math.max(10, Math.floor(leaseTtlMs / 3)),
  ),
  pollMs = LOCK_POLL_MS,
  warn = (message, error) => console.warn(message, error),
} = {}) {
  const inTabLocks = new Map();
  const lockWaiters = new Set();
  const resolveStorage = () =>
    typeof storage === "function" ? storage() : storage;
  const resolveLocks = () => (typeof locks === "function" ? locks() : locks);
  const resolveChannel = () =>
    customChannel !== undefined ? customChannel : defaultChannel;

  function notifyLockWaiters() {
    for (const wake of lockWaiters) wake();
  }

  const ch = resolveChannel();
  if (ch && ch !== defaultChannel) {
    const prevOnMessage = ch.onmessage;
    ch.onmessage = (event) => {
      if (event.data?.lockReleased) {
        notifyLockWaiters();
        return;
      }
      prevOnMessage?.(event);
    };
  }

  function createInTabOnlyLease() {
    let released = false;
    return {
      isHeld: () => !released,
      assertHeld: () => {
        if (released) {
          const error = new Error("Mutation send lock was released.");
          error.leaseLost = true;
          throw error;
        }
      },
      release: () => {
        released = true;
      },
    };
  }

  async function acquireCrossTabLease(name) {
    const store = resolveStorage();
    if (!store) {
      warn(
        "Cross-tab mutation lock storage is unavailable; falling back to in-tab exclusion.",
      );
      return createInTabOnlyLease();
    }
    const leaseKey = `anx:mutation-lock:${name}`;
    while (true) {
      const currentNow = now();
      let current = null;
      try {
        const raw = store.getItem(leaseKey);
        current = raw ? JSON.parse(raw) : null;
      } catch (error) {
        warn(
          "Cross-tab mutation lock storage is unavailable; falling back to in-tab exclusion.",
          error,
        );
        return createInTabOnlyLease();
      }
      if (
        !current ||
        current.owner === tabId ||
        !(current.expiresAt > currentNow)
      ) {
        const token = randomUUID();
        const candidate = {
          owner: tabId,
          token,
          expiresAt: currentNow + leaseTtlMs,
        };
        try {
          store.setItem(leaseKey, JSON.stringify(candidate));
          const verifyRaw = store.getItem(leaseKey);
          const verify = verifyRaw ? JSON.parse(verifyRaw) : null;
          if (
            verify &&
            verify.owner === tabId &&
            verify.token === token &&
            verify.expiresAt > now()
          ) {
            let released = false;
            let lost = false;
            let heartbeatTimer = null;
            const clearHeartbeat = () => {
              if (heartbeatTimer !== null) {
                clearInterval(heartbeatTimer);
                heartbeatTimer = null;
              }
            };
            const renew = () => {
              if (released || lost) return false;
              try {
                const latestRaw = store.getItem(leaseKey);
                const latest = latestRaw ? JSON.parse(latestRaw) : null;
                if (
                  !latest ||
                  latest.owner !== tabId ||
                  latest.token !== token
                ) {
                  lost = true;
                  clearHeartbeat();
                  return false;
                }
                const refreshed = {
                  owner: tabId,
                  token,
                  expiresAt: now() + leaseTtlMs,
                };
                store.setItem(leaseKey, JSON.stringify(refreshed));
                const checkRaw = store.getItem(leaseKey);
                const check = checkRaw ? JSON.parse(checkRaw) : null;
                if (!check || check.owner !== tabId || check.token !== token) {
                  lost = true;
                  clearHeartbeat();
                  return false;
                }
                return true;
              } catch (error) {
                warn(
                  "Cross-tab mutation lock renewal failed; fencing further checkpoint writes.",
                  error,
                );
                lost = true;
                clearHeartbeat();
                return false;
              }
            };
            if (heartbeatIntervalMs > 0) {
              heartbeatTimer = setInterval(renew, heartbeatIntervalMs);
            }
            const isHeld = () => {
              if (released || lost) return false;
              try {
                const latestRaw = store.getItem(leaseKey);
                const latest = latestRaw ? JSON.parse(latestRaw) : null;
                if (
                  !latest ||
                  latest.owner !== tabId ||
                  latest.token !== token ||
                  !(latest.expiresAt > now())
                ) {
                  lost = true;
                  clearHeartbeat();
                  return false;
                }
                return true;
              } catch {
                lost = true;
                clearHeartbeat();
                return false;
              }
            };
            const assertHeld = () => {
              if (!isHeld()) {
                const error = new Error(
                  "Cross-tab mutation send lease was lost.",
                );
                error.leaseLost = true;
                throw error;
              }
            };
            const release = () => {
              released = true;
              clearHeartbeat();
              try {
                const latestRaw = store.getItem(leaseKey);
                const latest = latestRaw ? JSON.parse(latestRaw) : null;
                if (
                  latest &&
                  latest.owner === tabId &&
                  latest.token === token
                ) {
                  store.removeItem(leaseKey);
                }
              } catch {
                /* Best-effort cross-tab lease release. */
              }
              resolveChannel()?.postMessage({ lockReleased: name });
              notifyLockWaiters();
            };
            return { isHeld, assertHeld, release };
          }
          current = verify;
        } catch (error) {
          warn(
            "Cross-tab mutation lock storage is unavailable; falling back to in-tab exclusion.",
            error,
          );
          return createInTabOnlyLease();
        }
      }
      const waitNow = now();
      const waitMs = Math.min(
        pollMs,
        Math.max(10, (current?.expiresAt ?? waitNow + pollMs) - waitNow),
      );
      await new Promise((resolve) => {
        let timer;
        const wake = () => {
          clearTimeout(timer);
          lockWaiters.delete(wake);
          resolve();
        };
        lockWaiters.add(wake);
        timer = setTimeout(wake, waitMs);
      });
    }
  }

  function requestLock(scope, callback) {
    const name = `anx:mutation-send:${scope}`;
    const locksApi = resolveLocks();
    if (locksApi?.request) {
      const webLease = createInTabOnlyLease();
      return locksApi.request(name, async () => {
        try {
          return await callback(webLease);
        } finally {
          webLease.release();
        }
      });
    }
    const previous = inTabLocks.get(name) ?? Promise.resolve();
    const run = previous
      .catch(() => {})
      .then(async () => {
        const lease = await acquireCrossTabLease(name);
        try {
          return await callback(lease);
        } catch (error) {
          if (error && typeof error === "object" && !lease.isHeld()) {
            error.leaseLost = true;
          }
          throw error;
        } finally {
          lease.release();
        }
      });
    const settled = run.then(
      () => {},
      () => {},
    );
    inTabLocks.set(name, settled);
    settled.then(() => {
      if (inTabLocks.get(name) === settled) inTabLocks.delete(name);
    });
    return run;
  }

  return {
    requestMutationSendLock: requestLock,
    notifyLockWaiters,
  };
}
