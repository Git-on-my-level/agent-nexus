import { get } from "svelte/store";
import { coreClient } from "$lib/coreClient";
import { normalizeBrief } from "$lib/brief.js";
import { recoverInboxResponses } from "$lib/inboxResponseQueue.js";
import {
  liveInboxChanges,
  liveWorkspaceEvents,
} from "$lib/liveWorkspaceEvents.js";
import { readerScopeKey } from "$lib/readerScope.js";
import { staleWhileRevalidate } from "$lib/staleWhileRevalidate.js";

/**
 * The reader's `brief.v1`, shared by Decide, Watch and the initiative page.
 *
 * One read (`GET /brief`) per refresh, whatever the workspace size: core
 * bounds and materializes it. The snapshot is cached per reader scope, so
 * moving between the three screens paints at once and refreshes behind.
 * A failed refresh keeps the last snapshot and sets `error`; screens show a
 * banner with Retry, never the raw body (I5).
 */

let instance = null;
let instanceScope = "";

function create(scope) {
  return staleWhileRevalidate({
    scope,
    key: `${scope}::brief.v1`,
    currentScope: readerScopeKey,
    // Late results are dropped by the store's generation check.
    read: async () => normalizeBrief(await coreClient.getBrief()),
    maxAgeMs: 15_000,
  });
}

/** The store for the current reader. Recreated when the reader changes. */
export function briefStore() {
  const scope = readerScopeKey();
  if (!instance || instanceScope !== scope) {
    // Runs from a derived read (the nav badge) before the previous
    // mountBrief cleanups. Those cleanups own the live subscription:
    // zeroing the count here lets them drive it negative, and the next
    // mount takes the already-mounted branch and never subscribes.
    // Destroying the old store writes state, which a derived must not do,
    // so that waits until after the read.
    const old = instance;
    queueMicrotask(() => {
      old?.destroy();
    });
    instance = create(scope);
    instanceScope = scope;
  }
  return instance;
}

let mounts = 0;
let unmount = null;

/**
 * Mount the brief on a screen: refresh now, on reconnect and visibility, and
 * when an ask or work event lands. Mounts are counted, so the nav badge and
 * the page share one live subscription. Returns the cleanup.
 */
export function mountBrief() {
  const store = briefStore();
  mounts += 1;
  if (mounts === 1) {
    // Answers persisted before a reload or crash resume sending from here.
    void recoverInboxResponses().catch(() => {});
    let dirtyOnDisconnect = false;
    unmount = store.mount({
      connect: (refresh) => {
        // A hidden/offline gap must not discard an invalidation whose timer
        // was canceled, even when the display snapshot is still young.
        if (dirtyOnDisconnect) {
          dirtyOnDisconnect = false;
          void refresh();
        }
        // Both streams can describe the same write. Bound the combined live
        // read rate, including sustained receipts, with a trailing refresh.
        // Confirmed local mutations still use refreshBrief immediately.
        let lastStarted = Date.now();
        let timer = null;
        let dirty = false;
        let running = false;
        let stopped = false;
        const schedule = () => {
          if (stopped || running || timer !== null || !dirty) return;
          timer = setTimeout(
            async () => {
              timer = null;
              if (stopped) return;
              dirty = false;
              running = true;
              lastStarted = Date.now();
              try {
                await refresh();
              } finally {
                running = false;
                schedule();
              }
            },
            Math.max(0, 5000 - (Date.now() - lastStarted)),
          );
        };
        const invalidate = () => {
          dirty = true;
          schedule();
        };
        const stopInbox = liveInboxChanges({
          client: coreClient,
          onChange: invalidate,
        });
        const stopEvents = liveWorkspaceEvents({
          client: coreClient,
          onChange: invalidate,
          debounceMs: 800,
        });
        return () => {
          dirtyOnDisconnect ||= dirty;
          stopped = true;
          clearTimeout(timer);
          stopInbox();
          stopEvents();
        };
      },
    });
  } else {
    void store.refresh({ force: false });
  }
  let released = false;
  return () => {
    if (released) return;
    released = true;
    mounts -= 1;
    if (mounts === 0) {
      unmount?.();
      unmount = null;
    }
  };
}

/** Remove only the proposal version identified by a decided ruling receipt. */
export function withoutRulingProposal(brief, ruling) {
  if (
    !brief ||
    !ruling?.ruling_id ||
    !ruling.content_digest ||
    !["active", "superseded", "revoked"].includes(ruling.status)
  )
    return brief;

  // A different digest may be a replacement proposal under the same ID.
  // Keep it until the next authoritative read.
  const decisions = brief.decisions.filter(
    ({ rulingProposal }) =>
      rulingProposal?.ruling_id !== ruling.ruling_id ||
      rulingProposal.content_digest !== ruling.content_digest,
  );
  return decisions.length === brief.decisions.length
    ? brief
    : { ...brief, decisions };
}

/** Update the cached snapshot from a ruling receipt before refreshing.
 * Persist the change to sessionStorage on a best-effort basis.
 */
export function refreshBrief({ ruling } = {}) {
  const store = briefStore();
  if (ruling) {
    const { data } = get(store);
    const updated = withoutRulingProposal(data, ruling);
    // Preserve the last fetch time. The receipt only updates one decision.
    if (updated !== data) store.setData(updated);
  }
  return store.refresh({ force: true, replace: true });
}
