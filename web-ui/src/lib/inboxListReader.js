import { createInboxListCache, listQueryKey } from "./inboxListCache.js";
import { normalizeCounts, rowKey, sortThreads } from "./inboxThreadModel.js";
import { purgeWorkspaceViews } from "./workspaceViewCache.js";

/**
 * Own the current list request, remembered queries and trailing refresh.
 * A write supersedes any outstanding list read. Events during a read or
 * write are reconciled once that work finishes.
 * @param {import("./inboxThreadsStore.svelte.js").InboxThreadsStore} store
 */
export function createInboxListReader(store) {
  const cache = createInboxListCache({ now: () => store.now() });
  let listRead = null;
  let listAbort = null;
  let listSeq = 0;
  let rowsQuery = "";
  let rowsAt = 0;
  let writes = 0;
  let reconcile = false;
  let externalEvents = new Set();
  const recentEvents = new Set();
  let scheduled = false;

  /** @param {any[]} threads */
  function withKeys(threads) {
    const single = store.workspaces[0]?.key ?? "";
    return (threads ?? []).map((t) => {
      const workspaceKey = String(t.workspaceKey ?? single);
      return { ...t, workspaceKey, key: rowKey(workspaceKey, t.thread_id) };
    });
  }

  function refresh({ quiet, detail, preview }) {
    const query = listQueryKey(store);
    const current = listRead;
    if (current?.seq === listSeq && current.query === query) {
      current.detail ||= detail;
      current.preview ||= preview;
      if (!quiet) store.loading = true;
      return current.promise;
    }
    const read = { query, seq: listSeq + 1, quiet, detail, preview };
    listRead = read;
    read.promise = fetchList(read).finally(() => {
      if (listRead === read) {
        listRead = null;
        schedule();
      }
    });
    return read.promise;
  }

  async function fetchList(read) {
    const { quiet } = read;
    if (typeof store.source?.listThreads !== "function") return;
    listAbort?.abort();
    const abort = new AbortController();
    listAbort = abort;
    const seq = ++listSeq;
    if (!quiet) store.loading = true;
    try {
      const filter =
        Object.entries(store.filters).find(([, on]) => on)?.[0] ?? "";
      const result = await store.source.listThreads({
        mailbox: store.mailbox,
        scope: store.scope,
        q: store.q.trim(),
        filter,
        signal: abort.signal,
      });
      if (seq !== listSeq) return;
      store.rows = withKeys(result?.threads);
      rowsQuery = read.query;
      rowsAt = store.now();
      store.counts = normalizeCounts(result?.counts);
      store.perWorkspace = result?.perWorkspace ?? {};
      store.error = "";
      store.loaded = true;
      if (read.preview && store.mailbox === "inbox" && !store.liveRows.length)
        void loadWaitingPreview();
    } catch (error) {
      if (abort.signal.aborted || seq !== listSeq) return;
      store.error = error?.message || "Threads could not be loaded.";
      // The shell badge is the read every page makes. A denial here revokes
      // every display snapshot for this reader, same as a denied brief.
      const status = error?.status ?? error?.coreHttpStatus;
      if (status === 401 || status === 403) {
        store.clearReader();
        for (const scope of new Set(
          store.workspaces.map((ws) => ws.scope).filter(Boolean),
        ))
          purgeWorkspaceViews(scope, error);
      }
      return;
    } finally {
      if (seq === listSeq) store.loading = false;
    }
    if (
      read.detail &&
      seq === listSeq &&
      store.selectedKey &&
      !store.pending[store.selectedKey]?.length
    )
      void store.loadDetail(store.selectedKey, { quiet: true });
  }

  async function loadWaitingPreview() {
    const seq = listSeq;
    try {
      const result = await store.source.listThreads({
        mailbox: "waiting",
        scope: store.scope,
        q: "",
        filter: "",
      });
      if (seq !== listSeq) return;
      store.waitingPreview = sortThreads(withKeys(result?.threads)).slice(0, 6);
    } catch {
      if (seq === listSeq) store.waitingPreview = [];
    }
  }

  /** Remember the list on screen before the query changes. */
  function keepList() {
    if (rowsQuery) cache.set(rowsQuery, store.rows, rowsAt);
  }

  /**
   * Paint the list last seen for the new query at once and revalidate it
   * quietly; with nothing remembered, load it as before.
   */
  function showList(autoSelect) {
    const query = listQueryKey(store);
    const seen =
      query === rowsQuery
        ? { rows: store.rows, at: rowsAt }
        : cache.get(query);
    if (seen) {
      store.rows = seen.rows;
      rowsQuery = query;
      rowsAt = seen.at;
      selectFirst(autoSelect);
    }
    return store.refresh({ quiet: Boolean(seen), detail: false }).then(() =>
      selectFirst(autoSelect),
    );
  }

  function selectFirst(enabled) {
    if (!enabled) return;
    const current = store.liveRows.find((r) => r.key === store.selectedKey);
    if (!current) store.select(store.liveRows[0]?.key ?? "", { push: false });
  }

  function cancel() {
    listSeq++;
    listAbort?.abort();
    store.loading = false;
  }

  function clear() {
    cache.clear();
    rowsQuery = "";
    cancel();
    recentEvents.clear();
    externalEvents.clear();
    reconcile = false;
    writes = 0;
  }

  function beginWrite() {
    writes++;
    cancel();
  }

  function finishWrite() {
    writes--;
    schedule();
  }

  function recordMutation(detail) {
    listSeq++;
    store.loading = false;
    for (const entry of detail.entries ?? []) {
      if (entry.id) recentEvents.add(entry.id);
    }
    while (recentEvents.size > 512)
      recentEvents.delete(recentEvents.values().next().value);
    reconcile = true;
  }

  /** Return whether an event came from outside this store's own writes. */
  function invalidate(events) {
    let external = false;
    for (const event of events?.length ? events : [null]) {
      const id = event?.id || "";
      if (id && recentEvents.has(id)) continue;
      externalEvents.add(id);
      external = true;
    }
    if (externalEvents.size > 512) externalEvents = new Set([""]);
    schedule();
    return external;
  }

  function schedule() {
    if (
      store.disposed ||
      writes ||
      scheduled ||
      (!externalEvents.size && !reconcile)
    )
      return;
    // An event received during a read may have committed after its snapshot.
    // Reconcile once on completion, sharing that trailing read across bursts.
    if (listRead?.seq === listSeq) return;
    scheduled = true;
    queueMicrotask(() => {
      scheduled = false;
      if (store.disposed || writes) return;
      const external = [...externalEvents].some((id) => !recentEvents.has(id));
      externalEvents.clear();
      if (!external && !reconcile) return;
      reconcile = false;
      void store.refresh({ quiet: true, detail: external, preview: external });
    });
  }

  return {
    cache,
    refresh,
    keepList,
    showList,
    cancel,
    clear,
    beginWrite,
    finishWrite,
    recordMutation,
    invalidate,
  };
}
