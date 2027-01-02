/**
 * Threaded Inbox state shared by `/inbox` and the hosted unified inbox.
 * `source`: `{ unified, workspaces: [{ key, label, hue, organizationSlug,
 * workspaceSlug, client, scope }], listThreads({ mailbox, scope, q, filter,
 * signal }) => Promise<{ threads, counts, perWorkspace }> }`.
 * The list and detail readers coordinate requests for this store.
 * Writes live in inboxThreadActions.js.
 */
import {
  EMPTY_COUNTS,
  filtersOn,
  matchesThread,
  nextRowKey,
  normalizeCounts,
  normalizeMailbox,
  sortThreads,
  splitRowKey,
} from "./inboxThreadModel.js";
import { isDeskWorkspace } from "./inboxSources.js";
import { createInboxListReader } from "./inboxListReader.js";
import { createInboxDetailReader } from "./inboxDetailReader.js";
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
  loadingOlder = $state({});
  drafts = $state({});
  toOverride = $state({});
  /** key -> [{ id, body, state: "holding" | "sending" | "failed", error }] */
  pending = $state({});
  /** proposal id -> option index, while a pick is held or sending. */
  picks = $state({});
  justPicked = $state("");
  /** Checklist verdicts not sent yet, by proposal and revision. */
  itemVerdicts = $state({});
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

  #listReader = createInboxListReader(this);
  #detailReader = createInboxDetailReader(this);
  #roster = new InboxPickerRoster(this);
  #denials = new Map();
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
      const keep = to === "waiting" || this.pending[r.key]?.some((p) => p.action === "reply" && p.state !== "failed");
      if (!to || to === r.mailbox) rows.push(r);
      else if (r.key === this.selectedKey && keep) rows.push(includeGhost ? { ...r, ghostOf: to } : r);
    }
    const ghost = this.ghost?.row;
    if (includeGhost && ghost && !rows.some((r) => r.key === ghost.key))
      rows.push({ ...ghost, ghostOf: this.ghost.movedTo });
    return sortThreads(rows);
  }

  refresh({ quiet = false, detail = quiet, preview = true } = {}) {
    return this.#listReader.refresh({ quiet, detail, preview });
  }

  loadDetail(key, { quiet = false } = {}) {
    return this.#detailReader.loadDetail(key, quiet);
  }

  async loadEarlierEntries(key) {
    const entry = this.details[key];
    const current = entry?.detail;
    if (!current?.entries_truncated || this.loadingOlder[key]) return false;
    const seqOf = (item) => {
      const raw = String(item?.id ?? "");
      const idx = raw.lastIndexOf(":");
      if (idx < 0) return Number.MAX_SAFE_INTEGER;
      const n = Number(raw.slice(idx + 1));
      return Number.isInteger(n) && n >= 0 ? n + 1 : Number.MAX_SAFE_INTEGER;
    };
    let before = 0;
    for (const item of current.entries ?? []) {
      const seq = seqOf(item);
      if (seq > 1 && (before === 0 || seq < before)) before = seq;
    }
    if (!before) return false;
    const { workspaceKey, threadId } = splitRowKey(key);
    const ws = this.workspace(workspaceKey);
    if (!ws?.client) return false;
    const epoch = this.epoch;
    this.loadingOlder = { ...this.loadingOlder, [key]: true };
    try {
      const older = await ws.client.get(threadId, { entriesBefore: before });
      if (epoch !== this.epoch) return false;
      const latest = this.details[key]?.detail ?? current;
      const byId = new Map();
      for (const item of [...(older?.entries ?? []), ...(latest.entries ?? [])]) {
        if (item?.id) byId.set(item.id, item);
      }
      const merged = [...byId.values()].sort((a, b) => seqOf(a) - seqOf(b));
      this.applyDetail(key, {
        ...latest,
        entries: merged,
        entries_truncated: Boolean(older?.entries_truncated),
      });
      this.expanded = { ...this.expanded, [key]: true };
      return true;
    } finally {
      const next = { ...this.loadingOlder };
      delete next[key];
      this.loadingOlder = next;
    }
  }

  prefetchDetail(key) {
    this.#detailReader.prefetchDetail(key);
  }

  cancelPrefetch(key) {
    this.#detailReader.cancelPrefetch(key);
  }

  clearReader() {
    this.actions.dispose?.();
    this.epoch++;
    this.#listReader.clear();
    this.#detailReader.clear();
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
      this.itemVerdicts =
        {};
    this.ghost = this.banner = this.toast = this.zeroNote = null;
    this.#denials.clear();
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
      this.#listReader.cancel();
      this.#detailReader.invalidate(key);
      const details = { ...this.details };
      delete details[key];
      this.details = details;
      this.rows = this.rows.filter((r) => r.key !== key);
      this.#listReader.cache.remove(key);
      this.waitingPreview = this.waitingPreview.filter((r) => r.key !== key);
      if (this.ghost?.row?.key === key) this.ghost = null;
      if (this.banner?.key === key) this.banner = null;
    }
    const scope = this.workspace(splitRowKey(key).workspaceKey)?.scope;
    if (scope) purgeWorkspaceViews(scope, error);
  }

  beginWrite(key) {
    this.#detailReader.invalidate(key);
    this.#listReader.beginWrite();
    return this.epoch;
  }

  finishWrite(epoch) {
    if (epoch !== this.epoch) return;
    this.#listReader.finishWrite();
  }

  applyMutation(key, detail) {
    if (!detail?.thread) return;
    this.#detailReader.advance(key);
    this.#listReader.recordMutation(detail);
    this.applyDetail(key, detail);
    this.#detailReader.mark(key);
    if (key === this.selectedKey) {
      this.detailLoading = false;
      this.detailError = "";
    }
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
    // Someone else changed the workspace: no warmed detail is known fresh.
    if (this.#listReader.invalidate(events)) this.#detailReader.expireAll();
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
    this.#listReader.cache.apply(row);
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
    return this.#detailReader.select(key, { push, confirmed });
  }

  /** Fold a few fields into a row here and in every remembered list. */
  patchRow(key, fields) {
    this.rows = this.rows.map((r) => (r.key === key ? { ...r, ...fields } : r));
    this.#listReader.cache.patch(key, fields);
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
    this.#listReader.keepList();
    this.mailbox = normalizeMailbox(mailbox);
    this.reading = false;
    return this.#listReader.showList(autoSelect);
  }

  setScope(scope, { autoSelect = false } = {}) {
    this.resetView();
    this.#listReader.keepList();
    this.scope = scope || "all";
    return this.#listReader.showList(autoSelect);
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
