import { createDetailPrefetcher } from "./inboxDetailPrefetch.js";
import { createDetailRetry } from "./inboxDetailRetry.js";
import { splitRowKey } from "./inboxThreadModel.js";

function detailMatchesRow(cachedRow, listRow) {
  if (!listRow) return true;
  if (!cachedRow) return false;
  if (
    listRow.version != null &&
    cachedRow.version != null &&
    listRow.version !== cachedRow.version
  )
    return false;
  if (
    listRow.updated_at &&
    cachedRow.updated_at &&
    listRow.updated_at !== cachedRow.updated_at
  )
    return false;
  if (listRow.mailbox && cachedRow.mailbox && listRow.mailbox !== cachedRow.mailbox)
    return false;
  return true;
}

/**
 * Coordinate selection, foreground reads and speculative reads. Both read
 * paths check the same generation so an older response cannot undo a write.
 * @param {import("./inboxThreadsStore.svelte.js").InboxThreadsStore} store
 */
export function createInboxDetailReader(store) {
  let detailRead = null;
  let detailAbort = null;
  const detailGeneration = new Map();
  const retry = createDetailRetry({
    onRetrying: (value) => (store.detailRetrying = value),
  });
  const prefetch = createDetailPrefetcher({
    load: warmDetail,
    now: () => store.now(),
  });

  function loadDetail(key, quiet) {
    const generation = detailGeneration.get(key);
    const current = detailRead;
    if (
      current?.key === key &&
      current.generation === generation &&
      !detailAbort?.signal.aborted
    )
      return current.promise;
    const read = { key, generation };
    detailRead = read;
    read.promise = fetchDetail(key, quiet, generation).finally(() => {
      if (detailRead === read) detailRead = null;
    });
    return read.promise;
  }

  async function fetchDetail(key, quiet, generation) {
    const client = store.clientFor(key);
    const { threadId } = splitRowKey(key);
    if (!client || !threadId) return;
    detailAbort?.abort();
    const abort = new AbortController();
    detailAbort = abort;
    const stale = () =>
      abort.signal.aborted || generation !== detailGeneration.get(key);
    if (!quiet) {
      store.detailLoading = !store.details[key];
      store.detailError = "";
    }
    try {
      // A warm-up already on the wire for this thread is joined, not repeated.
      const get = () => client.get(threadId, { signal: abort.signal });
      const warming = prefetch.claim(key);
      const detail = await (warming ? warming.catch(get) : get());
      if (stale()) return;
      store.applyDetail(key, detail);
      prefetch.mark(key);
      retry.succeeded(key);
      store.detailError = "";
      return detail;
    } catch (error) {
      if (stale()) return;
      const { source } = store.perWorkspace[splitRowKey(key).workspaceKey] ?? {};
      const run = () => store.selectedKey === key && store.loadDetail(key);
      if (retry.failed(key, error, { source, run })) return;
      store.deny(key, error);
      if (!quiet || !store.details[key])
        store.detailError = error?.message || "This thread could not be loaded.";
    } finally {
      if (detailAbort === abort) store.detailLoading = false;
    }
  }

  // Warm a thread's detail on hover/focus or J/K; bounded & cancellable.
  function prefetchDetail(key) {
    if (!key || store.disposed || key === store.selectedKey) return;
    if (!store.clientFor(key) || !splitRowKey(key).threadId) return;
    void prefetch.prefetch(key);
  }

  function cancelPrefetch(key) {
    prefetch.cancel(key);
  }

  async function warmDetail(key, signal) {
    const generation = detailGeneration.get(key);
    const epoch = store.epoch;
    const era = prefetch.era;
    let detail;
    try {
      detail = await store.clientFor(key).get(splitRowKey(key).threadId, {
        signal,
      });
    } catch (error) {
      if (
        !signal.aborted &&
        epoch === store.epoch &&
        era === prefetch.era &&
        generation === detailGeneration.get(key)
      )
        store.deny(key, error);
      throw error;
    }
    if (
      signal.aborted ||
      epoch !== store.epoch ||
      era !== prefetch.era ||
      generation !== detailGeneration.get(key)
    )
      throw new Error("Stale thread detail.");
    store.applyDetail(key, detail);
    return detail;
  }

  function select(key, { push, confirmed }) {
    retry.keepOnly(key);
    if (!key) {
      detailAbort?.abort();
      store.selectedKey = "";
      store.reading = false;
      if (push) store.onSelect("");
      return;
    }
    if (store.ghost && store.ghost.row.key !== key) store.ghost = null;
    if (store.banner && store.banner.key !== key) store.banner = null;
    store.zeroNote = null;
    store.drawer = false;
    store.selectedKey = key;
    store.reading = true;
    if (push) store.onSelect(key);
    if (confirmed) return;
    // Warmed or just read, and the list row hasn't moved ahead since: nothing to fetch.
    const cached = store.details[key];
    const listRow = store.rows.find((r) => r.key === key);
    if (cached && prefetch.fresh(key) && detailMatchesRow(cached.row, listRow)) {
      detailAbort?.abort();
      store.detailLoading = false;
      store.detailError = "";
      return Promise.resolve(cached.detail);
    }
    if (cached && !detailMatchesRow(cached.row, listRow)) {
      prefetch.invalidate(key);
    }
    return store.loadDetail(key);
  }

  function advance(key) {
    detailGeneration.set(key, (detailGeneration.get(key) ?? 0) + 1);
  }

  function invalidate(key) {
    advance(key);
    prefetch.invalidate(key);
  }

  function clear() {
    prefetch.clear();
    detailAbort?.abort();
    retry.stop();
    detailGeneration.clear();
  }

  return {
    loadDetail,
    prefetchDetail,
    cancelPrefetch,
    select,
    advance,
    invalidate,
    expireAll: () => prefetch.invalidate(),
    mark: prefetch.mark,
    clear,
  };
}
