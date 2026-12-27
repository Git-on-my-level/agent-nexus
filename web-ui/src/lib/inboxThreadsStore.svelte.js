/**
 * Threaded Inbox state shared by `/inbox` and the hosted unified inbox.
 * `source`: `{ unified, workspaces: [{ key, label, hue, organizationSlug,
 * workspaceSlug, client, scope }], listThreads({ mailbox, scope, q, filter,
 * signal }) => Promise<{ threads, counts, perWorkspace }> }`.
 * Reads live here; writes live in inboxThreadActions.js.
 */
import {
  EMPTY_COUNTS,
  filtersOn,
  matchesThread,
  nextRowKey,
  normalizeCounts,
  normalizeMailbox,
  rowKey,
  sortThreads,
  splitRowKey,
} from "./inboxThreadModel.js";
import { isDeskWorkspace } from "./inboxSources.js";
import { createDetailPrefetcher } from "./inboxDetailPrefetch.js";
import { createDetailRetry } from "./inboxDetailRetry.js";
import { createInboxListCache, listQueryKey } from "./inboxListCache.js";
import { InboxPickerRoster } from "./inboxPickerRoster.svelte.js";
import { createInboxActions } from "./inboxThreadActions.js";
import { fallbackHints, resolveRecipient } from "./inboxRecipientFallback.js";
import { createSendJournal } from "./inboxThreadSend.js";
import { purgeWorkspaceViews } from "./workspaceViewCache.js";

export { singleWorkspaceSource } from "./inboxSources.js";

const NO_FILTERS = Object.freeze({
  unread: false,
  proposal: false,
  blocked: false,
});

export class InboxThreadsStore {
  mailbox = $state("inbox");
  /** "all" or one workspace key. */
  scope = $state("all");
  q = $state("");
  filters = $state({ ...NO_FILTERS });

  rows = $state([]);
  counts = $state({ ...EMPTY_COUNTS });
  perWorkspace = $state({});
  loading = $state(false);
  loaded = $state(false);
  error = $state("");

  selectedKey = $state("");
  details = $state({});
  detailError = $state("");
  detailLoading = $state(false);
  /** A cached workspace's thread read failed transiently; retrying. */
  detailRetrying = $state(false);

  /** A row kept in place after it left the mailbox, so nothing jumps. */
  ghost = $state(null);
  banner = $state(null);
  toast = $state(null);
  zeroNote = $state(null);
  waitingPreview = $state([]);

  expanded = $state({});
  drafts = $state({});
  toOverride = $state({});
  /** key -> [{ id, body, state: "holding" | "sending" | "failed", error }] */
  pending = $state({});
  /** proposal id -> option index, while a pick is held or sending. */
  picks = $state({});
  justPicked = $state("");
  /** Proposal id whose hand-off picker is open (keyboard pick of a hand-off). */
  handoffAsk = $state("");

  drawer = $state(false);
  modal = $state("");
  railOpen = $state(false);
  reading = $state(false);

  /** @type {any} */
  source = $state.raw({ unified: false, workspaces: [], listThreads: null });

  visibleRows = $derived(this.#visible(true));
  liveRows = $derived(this.#visible(false));
  transitions = $state({});
  selectedRow = $derived.by(() => {
    const key = this.selectedKey;
    const row = this.rowByKey(key);
    return row && this.transitions[key]
      ? { ...row, ...this.transitions[key].patch }
      : row;
  });
  detail = $derived(this.details[this.selectedKey]?.detail ?? null);
  unified = $derived(Boolean(this.source?.unified));
  workspaces = $derived(this.source?.workspaces ?? []);
  hasFilters = $derived(filtersOn(this.filters) || Boolean(this.q.trim()));

  #listRead = null;
  #detailRead = null;
  #listAbort = null;
  #detailAbort = null;
  #listSeq = 0;
  #roster = new InboxPickerRoster(this);
  #retry = createDetailRetry({ onRetrying: (v) => (this.detailRetrying = v) });
  #detailGeneration = new Map();
  #denials = new Map();
  #writes = 0;
  #reconcile = false;
  #externalEvents = new Set();
  #recentEvents = new Set();
  #scheduled = false;
  /** Query the current `rows` were read for, and when. */
  #rowsQuery = "";
  #rowsAt = 0;
  #lists = createInboxListCache({ now: () => this.now() });
  #prefetch = createDetailPrefetcher({
    load: (key, signal) => this.#warmDetail(key, signal),
    now: () => this.now(),
  });
  epoch = 0;
  disposed = false;

  /**
   * @param {any} source
   * @param {{ journal?: ReturnType<typeof createSendJournal>, now?: () => number, onSelect?: (key: string) => void }} [options]
   */
  constructor(source, { journal, now = () => Date.now(), onSelect } = {}) {
    this.source = source;
    this.journal = journal ?? createSendJournal();
    this.now = now;
    this.onSelect = onSelect ?? (() => {});
    this.actions = createInboxActions(this);
  }

  setSource(source) {
    if (this.source !== source) this.clearReader();
    this.source = source;
  }

  workspace(key) {
    return this.workspaces.find((w) => w.key === key) ?? null;
  }

  clientFor(key) {
    return this.workspace(splitRowKey(key).workspaceKey || key)?.client ?? null;
  }

  agentsFor(workspaceKey) {
    const roster = this.#roster.agents(workspaceKey);
    if (roster) return roster;
    const detailAgents =
      this.selectedRow?.workspaceKey === workspaceKey
        ? this.detail?.agents
        : [];
    const fromList = this.perWorkspace[workspaceKey]?.agents;
    return (fromList?.length ? fromList : detailAgents) ?? [];
  }

  pickerTotalsFor(workspaceKey) {
    return this.#roster.totals(workspaceKey);
  }

  searchAgents(workspaceKey, q, options) {
    return this.#roster.search(workspaceKey, q, options);
  }

  ensureAllAgents(workspaceKey) {
    return this.#roster.ensureAll(workspaceKey);
  }

  defaultRecipient(workspaceKey) {
    return String(
      this.perWorkspace[workspaceKey]?.default_recipient_actor_id ?? "",
    );
  }

  /**
   * Who a reply goes to and why: the composer override, else the owner,
   * else the deterministic fallback when the owner is System or inactive.
   */
  recipientPlan(key) {
    const row = this.rowByKey(key);
    const workspaceKey = row?.workspaceKey ?? splitRowKey(key).workspaceKey;
    if (isDeskWorkspace(this, workspaceKey))
      return { recipient: row?.owner_agent ?? null };
    const detail = this.details[key]?.detail;
    return resolveRecipient({
      owner: row?.owner_agent ?? null,
      override: this.toOverride[key] ?? "",
      agents: this.agentsFor(workspaceKey),
      defaultRecipientId: this.defaultRecipient(workspaceKey),
      hints: fallbackHints(detail?.entries, detail?.context),
      now: this.now(),
    });
  }

  /** The agent a reply goes to (see `recipientPlan`). */
  recipientFor(key) {
    return this.recipientPlan(key).recipient;
  }

  rowByKey(key) {
    // The list row matches the counts. A cached detail can still be older.
    return (
      this.rows.find((r) => r.key === key) ??
      this.details[key]?.row ??
      (this.ghost?.row?.key === key ? this.ghost.row : null) ??
      null
    );
  }

  /**
   * Where a write still in flight will leave `key`: a transition's patch, or
   * a held or sending reply's move to Waiting. Null once the write fails or
   * its outcome is uncertain, which puts the row back where core last had it.
   */
  optimisticPatch(key) {
    const transition = this.transitions[key];
    if (transition) return transition.retry ? null : transition.patch;
    return (
      this.pending[key]?.find((p) => p.optimistic && p.state !== "failed")
        ?.optimistic ?? null
    );
  }

  /** Mailbox count including writes that are still in flight. */
  countFor(mailbox, workspaceKey = this.scope) {
    const all = workspaceKey === "all" || !this.unified;
    const base = all
      ? (this.counts[mailbox] ?? 0)
      : normalizeCounts(this.perWorkspace[workspaceKey]?.counts)[mailbox];
    // A capped mailbox's exact size is unknown until the next list read.
    if (base >= 1000) return base;
    let delta = 0;
    for (const key of new Set([
      ...Object.keys(this.transitions),
      ...Object.keys(this.pending),
    ])) {
      const to = this.optimisticPatch(key)?.mailbox;
      const from = this.rowByKey(key)?.mailbox;
      if (!to || !from || from === to) continue;
      if (!all && splitRowKey(key).workspaceKey !== workspaceKey) continue;
      if (from === mailbox) delta -= 1;
      else if (to === mailbox) delta += 1;
    }
    return Math.max(0, base + delta);
  }

  #visible(includeGhost) {
    const opts = { q: this.q, filters: this.filters };
    const rows = [];
    for (const r of this.rows) {
      if (
        r.mailbox !== this.mailbox ||
        (this.scope !== "all" && r.workspaceKey !== this.scope) ||
        !matchesThread(r, opts)
      )
        continue;
      const to = this.optimisticPatch(r.key)?.mailbox;
      if (!to || to === r.mailbox) rows.push(r);
      // The open thread stays in place, marked as moved; others leave now.
      else if (r.key === this.selectedKey)
        rows.push(includeGhost ? { ...r, ghostOf: to } : r);
    }
    const ghost = this.ghost?.row;
    if (includeGhost && ghost && !rows.some((r) => r.key === ghost.key))
      rows.push({ ...ghost, ghostOf: this.ghost.movedTo });
    return sortThreads(rows);
  }

  /** @param {any[]} threads */
  #withKeys(threads) {
    const single = this.workspaces[0]?.key ?? "";
    return (threads ?? []).map((t) => {
      const workspaceKey = String(t.workspaceKey ?? single);
      return { ...t, workspaceKey, key: rowKey(workspaceKey, t.thread_id) };
    });
  }

  refresh({ quiet = false, detail = quiet, preview = true } = {}) {
    const query = listQueryKey(this);
    const current = this.#listRead;
    if (current?.seq === this.#listSeq && current.query === query) {
      current.detail ||= detail;
      current.preview ||= preview;
      if (!quiet) this.loading = true;
      return current.promise;
    }
    const read = { query, seq: this.#listSeq + 1, quiet, detail, preview };
    this.#listRead = read;
    read.promise = this.#fetchList(read).finally(() => {
      if (this.#listRead === read) {
        this.#listRead = null;
        this.#schedule();
      }
    });
    return read.promise;
  }

  async #fetchList(read) {
    const { quiet } = read;
    if (typeof this.source?.listThreads !== "function") return;
    this.#listAbort?.abort();
    const abort = new AbortController();
    this.#listAbort = abort;
    const seq = ++this.#listSeq;
    if (!quiet) this.loading = true;
    try {
      const filter =
        Object.entries(this.filters).find(([, on]) => on)?.[0] ?? "";
      const result = await this.source.listThreads({
        mailbox: this.mailbox,
        scope: this.scope,
        q: this.q.trim(),
        filter,
        signal: abort.signal,
      });
      if (seq !== this.#listSeq) return;
      this.rows = this.#withKeys(result?.threads);
      this.#rowsQuery = read.query;
      this.#rowsAt = this.now();
      this.counts = normalizeCounts(result?.counts);
      this.perWorkspace = result?.perWorkspace ?? {};
      this.error = "";
      this.loaded = true;
      if (read.preview && this.mailbox === "inbox" && !this.liveRows.length)
        void this.#loadWaitingPreview();
    } catch (error) {
      if (abort.signal.aborted || seq !== this.#listSeq) return;
      this.error = error?.message || "Threads could not be loaded.";
      // The shell badge is the read every page makes. A denial here revokes
      // every display snapshot for this reader, same as a denied brief.
      const status = error?.status ?? error?.coreHttpStatus;
      if (status === 401 || status === 403) {
        this.clearReader();
        for (const scope of new Set(
          this.workspaces.map((ws) => ws.scope).filter(Boolean),
        ))
          purgeWorkspaceViews(scope, error);
      }
      return;
    } finally {
      if (seq === this.#listSeq) this.loading = false;
    }
    if (
      read.detail &&
      seq === this.#listSeq &&
      this.selectedKey &&
      !this.pending[this.selectedKey]?.length
    )
      void this.loadDetail(this.selectedKey, { quiet: true });
  }

  async #loadWaitingPreview() {
    const seq = this.#listSeq;
    try {
      const result = await this.source.listThreads({
        mailbox: "waiting",
        scope: this.scope,
        q: "",
        filter: "",
      });
      if (seq !== this.#listSeq) return;
      this.waitingPreview = sortThreads(this.#withKeys(result?.threads)).slice(
        0,
        6,
      );
    } catch {
      if (seq === this.#listSeq) this.waitingPreview = [];
    }
  }

  loadDetail(key, { quiet = false } = {}) {
    const generation = this.#detailGeneration.get(key);
    const current = this.#detailRead;
    if (
      current?.key === key &&
      current.generation === generation &&
      !this.#detailAbort?.signal.aborted
    )
      return current.promise;
    const read = { key, generation };
    this.#detailRead = read;
    read.promise = this.#fetchDetail(key, quiet, generation).finally(() => {
      if (this.#detailRead === read) this.#detailRead = null;
    });
    return read.promise;
  }

  async #fetchDetail(key, quiet, generation) {
    const client = this.clientFor(key);
    const { threadId } = splitRowKey(key);
    if (!client || !threadId) return;
    this.#detailAbort?.abort();
    const abort = new AbortController();
    this.#detailAbort = abort;
    const stale = () =>
      abort.signal.aborted || generation !== this.#detailGeneration.get(key);
    if (!quiet) {
      this.detailLoading = !this.details[key];
      this.detailError = "";
    }
    try {
      // A warm-up already on the wire for this thread is joined, not repeated.
      const get = () => client.get(threadId, { signal: abort.signal });
      const warming = this.#prefetch.claim(key);
      const detail = await (warming ? warming.catch(get) : get());
      if (stale()) return;
      this.applyDetail(key, detail);
      this.#prefetch.mark(key);
      this.#retry.succeeded(key);
      this.detailError = "";
      return detail;
    } catch (error) {
      if (stale()) return;
      const { source } = this.perWorkspace[splitRowKey(key).workspaceKey] ?? {};
      const run = () => this.selectedKey === key && this.loadDetail(key);
      if (this.#retry.failed(key, error, { source, run })) return;
      this.deny(key, error);
      if (!quiet || !this.details[key])
        this.detailError = error?.message || "This thread could not be loaded.";
    } finally {
      if (this.#detailAbort === abort) this.detailLoading = false;
    }
  }

  // Warm a thread's detail on hover/focus or J/K; bounded & cancellable.
  prefetchDetail(key) {
    if (!key || this.disposed || key === this.selectedKey) return;
    if (!this.clientFor(key) || !splitRowKey(key).threadId) return;
    void this.#prefetch.prefetch(key);
  }
  cancelPrefetch(key) {
    this.#prefetch.cancel(key);
  }
  async #warmDetail(key, signal) {
    const generation = this.#detailGeneration.get(key);
    const epoch = this.epoch;
    const era = this.#prefetch.era;
    let detail;
    try {
      detail = await this.clientFor(key).get(splitRowKey(key).threadId, {
        signal,
      });
    } catch (error) {
      if (
        !signal.aborted &&
        epoch === this.epoch &&
        era === this.#prefetch.era &&
        generation === this.#detailGeneration.get(key)
      )
        this.deny(key, error);
      throw error;
    }
    if (
      signal.aborted ||
      epoch !== this.epoch ||
      era !== this.#prefetch.era ||
      generation !== this.#detailGeneration.get(key)
    )
      throw new Error("Stale thread detail.");
    this.applyDetail(key, detail);
    return detail;
  }

  clearReader() {
    this.actions.dispose?.();
    this.#lists.clear();
    this.#prefetch.clear();
    this.#rowsQuery = "";
    this.epoch++;
    this.#listSeq++;
    this.#listAbort?.abort();
    this.#detailAbort?.abort();
    this.#retry.stop();
    this.loading = this.detailLoading = this.loaded = false;
    this.selectedKey = "";
    this.reading = false;
    this.rows = this.waitingPreview = [];
    this.details = this.perWorkspace = {};
    this.#roster.clear();
    this.counts = { ...EMPTY_COUNTS };
    this.pending =
      this.transitions =
      this.drafts =
      this.toOverride =
      this.picks =
        {};
    this.ghost = this.banner = this.toast = this.zeroNote = null;
    this.#recentEvents.clear();
    this.#externalEvents.clear();
    this.#detailGeneration.clear();
    this.#denials.clear();
    this.#reconcile = false;
    this.#writes = 0;
  }

  accessVersion(key) {
    return this.#denials.get(key) ?? 0;
  }

  deny(key, error) {
    if (![401, 403, 404].includes(error?.status ?? error?.coreHttpStatus))
      return;
    if ((error.status ?? error.coreHttpStatus) === 401) this.clearReader();
    else {
      this.#denials.set(key, this.accessVersion(key) + 1);
      const transitions = { ...this.transitions };
      delete transitions[key];
      this.transitions = transitions;
      this.#listSeq++;
      this.#listAbort?.abort();
      this.loading = false;
      this.#detailGeneration.set(
        key,
        (this.#detailGeneration.get(key) ?? 0) + 1,
      );
      const details = { ...this.details };
      delete details[key];
      this.details = details;
      this.rows = this.rows.filter((r) => r.key !== key);
      this.#lists.remove(key);
      this.#prefetch.invalidate(key);
      this.waitingPreview = this.waitingPreview.filter((r) => r.key !== key);
      if (this.ghost?.row?.key === key) this.ghost = null;
      if (this.banner?.key === key) this.banner = null;
    }
    const scope = this.workspace(splitRowKey(key).workspaceKey)?.scope;
    if (scope) purgeWorkspaceViews(scope, error);
  }

  beginWrite(key) {
    this.#writes++;
    this.#detailGeneration.set(key, (this.#detailGeneration.get(key) ?? 0) + 1);
    this.#prefetch.invalidate(key);
    this.#listSeq++;
    this.#listAbort?.abort();
    this.loading = false;
    return this.epoch;
  }

  finishWrite(epoch) {
    if (epoch !== this.epoch) return;
    this.#writes--;
    this.#schedule();
  }

  applyMutation(key, detail) {
    if (!detail?.thread) return;
    this.#detailGeneration.set(key, (this.#detailGeneration.get(key) ?? 0) + 1);
    this.#listSeq++;
    this.loading = false;
    for (const entry of detail.entries ?? []) {
      if (entry.id) this.#recentEvents.add(entry.id);
    }
    while (this.#recentEvents.size > 512)
      this.#recentEvents.delete(this.#recentEvents.values().next().value);
    this.applyDetail(key, detail);
    this.#prefetch.mark(key);
    if (key === this.selectedKey) {
      this.detailLoading = false;
      this.detailError = "";
    }
    this.#reconcile = true;
  }

  patchCounts(key, from, to) {
    const workspaceKey = splitRowKey(key).workspaceKey;
    const info = this.perWorkspace[workspaceKey];
    if (
      !info?.counts ||
      from === to ||
      !Object.hasOwn(EMPTY_COUNTS, from) ||
      !Object.hasOwn(EMPTY_COUNTS, to) ||
      info.source === "none"
    )
      return;
    const counts = normalizeCounts(info.counts);
    // A capped mailbox's exact size is unknown until the next list read.
    const subtract = counts[from] > 0 && counts[from] < 1000 ? 1 : 0;
    const add = counts[to] < 1000 ? 1 : 0;
    counts[from] -= subtract;
    counts[to] += add;
    this.perWorkspace = {
      ...this.perWorkspace,
      [workspaceKey]: { ...info, counts },
    };
    this.counts = {
      ...this.counts,
      [from]: Math.max(0, this.counts[from] - subtract),
      [to]: this.counts[to] + add,
    };
  }

  invalidate(events) {
    if (events?.some((e) => e?.type === "agents_changed"))
      this.#roster.expire();
    let external = false;
    for (const event of events?.length ? events : [null]) {
      const id = event?.id || "";
      if (id && this.#recentEvents.has(id)) continue;
      this.#externalEvents.add(id);
      external = true;
    }
    // Someone else changed the workspace: no warmed detail is known fresh.
    if (external) this.#prefetch.invalidate();
    if (this.#externalEvents.size > 512) this.#externalEvents = new Set([""]);
    this.#schedule();
  }

  #schedule() {
    if (
      this.disposed ||
      this.#writes ||
      this.#scheduled ||
      (!this.#externalEvents.size && !this.#reconcile)
    )
      return;
    // An event received during a read may have committed after its snapshot.
    // Reconcile once on completion, sharing that trailing read across bursts.
    if (this.#listRead?.seq === this.#listSeq) return;
    this.#scheduled = true;
    queueMicrotask(() => {
      this.#scheduled = false;
      if (this.disposed || this.#writes) return;
      const external = [...this.#externalEvents].some(
        (id) => !this.#recentEvents.has(id),
      );
      this.#externalEvents.clear();
      if (!external && !this.#reconcile) return;
      this.#reconcile = false;
      void this.refresh({ quiet: true, detail: external, preview: external });
    });
  }

  /** Store a fresh InboxThreadDetail and fold its summary into the list row. */
  applyDetail(key, detail) {
    if (!detail?.thread) return;
    const { workspaceKey } = splitRowKey(key);
    const row = { ...detail.thread, workspaceKey, key };
    this.details = { ...this.details, [key]: { detail, row } };
    if (this.rows.some((r) => r.key === key))
      this.rows = this.rows.map((r) => (r.key === key ? { ...r, ...row } : r));
    else if (row.mailbox === this.mailbox) this.rows = [...this.rows, row];
    this.#lists.apply(row);
    if (this.ghost?.row?.key === key && row.mailbox === this.mailbox)
      this.ghost = null;
  }

  /** Keep a row in the list after it moves out, marked "moved to X". */
  holdGhost(key, movedTo) {
    const row = this.rowByKey(key);
    if (!row || movedTo === this.mailbox) return;
    this.ghost = { row: { ...row }, movedTo };
    this.rows = this.rows.filter((r) => r.key !== key);
  }

  select(key, { push = true, confirmed = false } = {}) {
    this.#retry.keepOnly(key);
    if (!key) {
      this.#detailAbort?.abort();
      this.selectedKey = "";
      this.reading = false;
      if (push) this.onSelect("");
      return;
    }
    if (this.ghost && this.ghost.row.key !== key) this.ghost = null;
    if (this.banner && this.banner.key !== key) this.banner = null;
    this.zeroNote = null;
    this.drawer = false;
    this.selectedKey = key;
    this.reading = true;
    if (push) this.onSelect(key);
    const row = this.rowByKey(key);
    if (row?.unread) void this.actions.markRead(key, false);
    if (confirmed) return;
    // Warmed or just read, with no change reported since: nothing to fetch.
    if (this.details[key] && this.#prefetch.fresh(key)) {
      this.#detailAbort?.abort();
      this.detailLoading = false;
      this.detailError = "";
      return Promise.resolve(this.details[key].detail);
    }
    return this.loadDetail(key);
  }

  /** Fold a few fields into a row here and in every remembered list. */
  patchRow(key, fields) {
    this.rows = this.rows.map((r) => (r.key === key ? { ...r, ...fields } : r));
    this.#lists.patch(key, fields);
  }

  /** J / K: move through the visible list. */
  move(delta) {
    const rows = this.visibleRows;
    if (!rows.length) return "";
    const i = rows.findIndex((r) => r.key === this.selectedKey);
    const n =
      rows[Math.max(0, Math.min(rows.length - 1, i < 0 ? 0 : i + delta))];
    if (n && n.key !== this.selectedKey) this.select(n.key);
    // Warm the rows the reader will reach next in this direction.
    const at = rows.indexOf(n);
    for (const step of [1, 2])
      this.prefetchDetail(rows[at + step * Math.sign(delta)]?.key);
    return n?.key ?? "";
  }

  next() {
    const key = nextRowKey(this.visibleRows, this.selectedKey, this.mailbox);
    this.ghost = this.banner = null;
    this.select(key || "");
  }

  resetView() {
    this.ghost = this.banner = this.zeroNote = null;
    this.drawer = this.railOpen = false;
  }

  setMailbox(mailbox, { autoSelect = false } = {}) {
    this.resetView();
    this.#keepList();
    this.mailbox = normalizeMailbox(mailbox);
    this.reading = false;
    return this.#showList(autoSelect);
  }

  setScope(scope, { autoSelect = false } = {}) {
    this.resetView();
    this.#keepList();
    this.scope = scope || "all";
    return this.#showList(autoSelect);
  }

  /** Remember the list on screen before the query changes. */
  #keepList() {
    if (this.#rowsQuery)
      this.#lists.set(this.#rowsQuery, this.rows, this.#rowsAt);
  }

  /**
   * Paint the list last seen for the new query at once and revalidate it
   * quietly; with nothing remembered, load it as before.
   */
  #showList(autoSelect) {
    const query = listQueryKey(this);
    const seen =
      query === this.#rowsQuery
        ? { rows: this.rows, at: this.#rowsAt }
        : this.#lists.get(query);
    if (seen) {
      this.rows = seen.rows;
      this.#rowsQuery = query;
      this.#rowsAt = seen.at;
      this.#autoSelect(autoSelect);
    }
    return this.refresh({ quiet: Boolean(seen), detail: false }).then(() =>
      this.#autoSelect(autoSelect),
    );
  }

  #autoSelect(enabled) {
    if (!enabled) return;
    const current = this.liveRows.find((r) => r.key === this.selectedKey);
    if (!current) this.select(this.liveRows[0]?.key ?? "", { push: false });
  }

  setQuery(q) {
    this.q = q;
    this.ghost = null;
  }

  toggleFilter(name) {
    this.filters = { ...this.filters, [name]: !this.filters[name] };
    this.ghost = null;
  }

  clearFilters() {
    this.filters = { ...NO_FILTERS };
    this.q = "";
  }

  showToast(text, { undo = null } = {}) {
    this.toast = { text, undo, id: (this.toast?.id ?? 0) + 1 };
  }

  setDraft(key, value) {
    this.drafts = { ...this.drafts, [key]: value };
  }

  toggleExpanded(key) {
    this.expanded = { ...this.expanded, [key]: !this.expanded[key] };
  }

  dispose() {
    this.disposed = true;
    this.clearReader();
  }
}
