/**
 * State for the threaded Inbox, shared by the single-workspace `/inbox` and
 * the hosted cross-workspace unified inbox. Both hand the store a source:
 *
 *   {
 *     unified: boolean,                 // more than one workspace on screen
 *     workspaces: [{ key, label, hue, organizationSlug, workspaceSlug,
 *                    client, scope }],  // client = createInboxThreadsClient
 *     listThreads({ mailbox, scope, q, filter, signal }) => Promise<{
 *       threads,                        // InboxThreadSummary + workspaceKey
 *       counts, perWorkspace,           // perWorkspace[key] = { counts,
 *     }>,                               //   agents, default_recipient_actor_id,
 *   }                                   //   source, banner, as_of }
 *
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
import { createInboxActions } from "./inboxThreadActions.js";
import { fallbackHints, resolveRecipient } from "./inboxRecipientFallback.js";
import { createSendJournal } from "./inboxThreadSend.js";
import { purgeWorkspaceViews } from "./workspaceViewCache.js";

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
  #rosterLoaded = new Set();
  #pickerAgents = $state({});
  #pickerTotals = $state({});
  #detailGeneration = new Map();
  #denials = new Map();
  #writes = 0;
  #reconcile = false;
  #externalEvents = new Set();
  #recentEvents = new Set();
  #scheduled = false;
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
    if (this.#pickerAgents[workspaceKey])
      return this.#pickerAgents[workspaceKey];
    const detailAgents =
      this.selectedRow?.workspaceKey === workspaceKey
        ? this.detail?.agents
        : [];
    const fromList = this.perWorkspace[workspaceKey]?.agents;
    return (fromList?.length ? fromList : detailAgents) ?? [];
  }

  /** `{ total, truncated }` from the picker roster, or null (older core). */
  pickerTotalsFor(workspaceKey) {
    return this.#pickerTotals[workspaceKey] ?? null;
  }

  /**
   * Server-side picker search (`agents=all&agent_q=`) for rosters past the
   * 100-agent cap. Read-only: the cached roster and lists stay untouched.
   */
  async searchAgents(workspaceKey, q, { signal } = {}) {
    const client = this.workspace(String(workspaceKey ?? "").trim())?.client;
    const term = String(q ?? "").trim();
    if (!client?.list || !term) return null;
    const body = await client.list({
      limit: 1,
      agents: "all",
      agent_q: term,
      signal,
    });
    const agents = Array.isArray(body?.agents) ? body.agents : null;
    if (!agents) return null;
    return {
      agents: agents.map((agent, pickerRank) => ({ ...agent, pickerRank })),
      total: Number.isInteger(body?.agents_total)
        ? body.agents_total
        : agents.length,
      truncated: body?.agents_truncated === true,
    };
  }

  /** Fetch the full bounded agent roster (?agents=all) for recipient pickers. */
  async ensureAllAgents(workspaceKey) {
    const key = String(workspaceKey ?? "").trim();
    if (!key || this.#rosterLoaded.has(key)) return;
    const client = this.workspace(key)?.client;
    if (!client?.list) return;
    this.#rosterLoaded.add(key);
    const epoch = this.epoch;
    try {
      const body = await client.list({ limit: 1, agents: "all" });
      if (this.epoch !== epoch) return;
      const agents = Array.isArray(body?.agents) ? body.agents : null;
      if (!agents) {
        this.#rosterLoaded.delete(key);
        return;
      }
      this.#pickerAgents = {
        ...this.#pickerAgents,
        [key]: agents.map((agent, pickerRank) => ({ ...agent, pickerRank })),
      };
      if (Number.isInteger(body?.agents_total))
        this.#pickerTotals = {
          ...this.#pickerTotals,
          [key]: {
            total: body.agents_total,
            truncated: body?.agents_truncated === true,
          },
        };
      const cur = this.perWorkspace[key] ?? {};
      this.perWorkspace = {
        ...this.perWorkspace,
        [key]: {
          ...cur,
          agents,
          default_recipient_actor_id:
            body?.default_recipient_actor_id ??
            cur.default_recipient_actor_id ??
            "",
        },
      };
    } catch (error) {
      if (epoch !== this.epoch) return;
      if ([401, 403].includes(error?.status)) this.clearReader();
      this.#rosterLoaded.delete(key);
    }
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
    return (
      this.details[key]?.row ??
      this.rows.find((r) => r.key === key) ??
      (this.ghost?.row?.key === key ? this.ghost.row : null) ??
      null
    );
  }

  countFor(mailbox, workspaceKey = this.scope) {
    if (workspaceKey === "all" || !this.unified)
      return this.counts[mailbox] ?? 0;
    return normalizeCounts(this.perWorkspace[workspaceKey]?.counts)[mailbox];
  }

  #visible(includeGhost) {
    const opts = { q: this.q, filters: this.filters };
    const rows = this.rows.filter(
      (r) =>
        r.mailbox === this.mailbox &&
        (this.scope === "all" || r.workspaceKey === this.scope) &&
        matchesThread(r, opts),
    );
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
    const query = JSON.stringify([
      this.scope,
      this.mailbox,
      this.q.trim(),
      this.filters,
    ]);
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
    if (!quiet) {
      this.detailLoading = !this.details[key];
      this.detailError = "";
    }
    try {
      const detail = await client.get(threadId, { signal: abort.signal });
      if (
        abort.signal.aborted ||
        generation !== this.#detailGeneration.get(key)
      )
        return;
      this.applyDetail(key, detail);
      this.detailError = "";
      return detail;
    } catch (error) {
      if (
        abort.signal.aborted ||
        generation !== this.#detailGeneration.get(key)
      )
        return;
      this.deny(key, error);
      if (!quiet || !this.details[key])
        this.detailError = error?.message || "This thread could not be loaded.";
    } finally {
      if (this.#detailAbort === abort) this.detailLoading = false;
    }
  }

  clearReader() {
    this.actions.dispose?.();
    this.epoch++;
    this.#listSeq++;
    this.#listAbort?.abort();
    this.#detailAbort?.abort();
    this.loading = this.detailLoading = this.loaded = false;
    this.selectedKey = "";
    this.reading = false;
    this.rows = this.waitingPreview = [];
    this.details = this.perWorkspace = this.#pickerAgents = {};
    this.#pickerTotals = {};
    this.counts = { ...EMPTY_COUNTS };
    this.pending =
      this.transitions =
      this.drafts =
      this.toOverride =
      this.picks =
        {};
    this.ghost = this.banner = this.toast = this.zeroNote = null;
    this.#rosterLoaded.clear();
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
      this.#rosterLoaded.clear();
    for (const event of events?.length ? events : [null]) {
      const id = event?.id || "";
      if (!id || !this.#recentEvents.has(id)) this.#externalEvents.add(id);
    }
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
    if (!confirmed) return this.loadDetail(key);
  }

  /** J / K: move through the visible list. */
  move(delta) {
    const rows = this.visibleRows;
    if (!rows.length) return "";
    const i = rows.findIndex((r) => r.key === this.selectedKey);
    const n =
      rows[Math.max(0, Math.min(rows.length - 1, i < 0 ? 0 : i + delta))];
    if (n && n.key !== this.selectedKey) this.select(n.key);
    return n?.key ?? "";
  }

  next() {
    const key = nextRowKey(this.visibleRows, this.selectedKey, this.mailbox);
    this.ghost = null;
    this.banner = null;
    if (key) this.select(key);
    else this.select("");
  }

  resetView() {
    this.ghost = null;
    this.banner = null;
    this.zeroNote = null;
    this.drawer = false;
    this.railOpen = false;
  }

  setMailbox(mailbox, { autoSelect = false } = {}) {
    this.resetView();
    this.mailbox = normalizeMailbox(mailbox);
    this.reading = false;
    return this.refresh().then(() => this.#autoSelect(autoSelect));
  }

  setScope(scope, { autoSelect = false } = {}) {
    this.resetView();
    this.scope = scope || "all";
    return this.refresh().then(() => this.#autoSelect(autoSelect));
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

/**
 * Single-workspace source: one client, counts and agents straight from
 * `GET /inbox/threads`.
 */
export function singleWorkspaceSource({
  key,
  label,
  organizationSlug,
  workspaceSlug,
  client,
  scope = "",
}) {
  return {
    unified: false,
    workspaces: [
      { key, label, hue: 1, organizationSlug, workspaceSlug, client, scope },
    ],
    async listThreads({ mailbox, q, filter, signal }) {
      const body = await client.list({
        mailbox,
        q,
        filter,
        limit: 100,
        signal,
      });
      return {
        threads: (body?.threads ?? []).map((t) => ({
          ...t,
          workspaceKey: key,
        })),
        counts: body?.counts,
        perWorkspace: {
          [key]: {
            counts: body?.counts,
            agents: body?.agents ?? [],
            default_recipient_actor_id: body?.default_recipient_actor_id ?? "",
            source: "live",
          },
        },
      };
    },
  };
}
