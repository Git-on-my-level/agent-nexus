/**
 * Pure model for the compact agent picker (`To` menu, `@` mention menu and
 * the New thread recipient field): ranking, grouping, filtering and the
 * honest truncation note. No I/O and no DOM.
 */

import { ambiguousNames, parseAgentIdentity } from "./agentIdentity.js";

/** A filter box appears once the roster is longer than this. */
export const PICKER_FILTER_MIN = 8;
/** The server's bounded roster for `agents=all` (core `inboxRosterCap`). */
export const ROSTER_CAP = 100;
/** The @ menu stays short; typing narrows it. */
export const MENTION_LIMIT = 8;
/** Pause after typing before searching the whole roster on the server. */
export const PICKER_SEARCH_DEBOUNCE_MS = 200;

const RANK = { online: 0, answer_only: 1, offline: 2 };

/** @param {unknown} v */
const text = (v) => String(v ?? "").trim();

function signalMs(agent) {
  const t = Date.parse(
    text(agent?.last_signal_at || agent?.active_run?.started_at),
  );
  return Number.isFinite(t) ? t : 0;
}

/** Presence bucket: online, answer_only or offline (unknown counts as offline). */
export function presenceBucket(agent) {
  const s = text(agent?.wake_state);
  return s in RANK ? s : "offline";
}

/**
 * Online first, then answers-on-check-in, then offline; within a bucket the
 * most recent signal first, then name. `pinnedId` and `ownerId` lead.
 *
 * @param {any[]} agents
 * @param {{ pinnedId?: string, ownerId?: string }} [opts]
 */
export function rankAgents(agents, { pinnedId = "", ownerId = "" } = {}) {
  const lead = (a) => (a.id === pinnedId ? 0 : a.id === ownerId ? 1 : 2);
  return [...(agents ?? [])]
    .filter((a) => text(a?.id))
    .map((a) => ({ a, id: parseAgentIdentity(a) }))
    .sort(
      (x, y) =>
        lead(x.a) - lead(y.a) ||
        RANK[presenceBucket(x.a)] - RANK[presenceBucket(y.a)] ||
        (Number.isInteger(x.a.pickerRank) && Number.isInteger(y.a.pickerRank)
          ? x.a.pickerRank - y.a.pickerRank
          : signalMs(y.a) - signalMs(x.a)) ||
        x.id.name.localeCompare(y.id.name) ||
        x.id.host.localeCompare(y.id.host),
    )
    .map(({ a }) => a);
}

/**
 * Whether `agent` matches the filter text: a substring of its name, host,
 * short host label or handle.
 * @param {any} agent
 * @param {string} q
 */
export function matchesAgent(agent, q) {
  const needle = text(q).toLowerCase().replace(/^@/, "");
  if (!needle) return true;
  const id = parseAgentIdentity(agent);
  return [id.name, id.host, id.hostLabel, id.handle, id.full].some((v) =>
    v.toLowerCase().includes(needle),
  );
}

/**
 * @typedef {{ agent: any, id: string, name: string, host: string, hostLabel: string, full: string, bucket: string, strong: boolean }} PickerRow
 * @typedef {{ id: "lead" | "online" | "later" | "offline", label: string, rows: PickerRow[], collapsed: boolean }} PickerGroup
 */

/**
 * The picker's groups. The current recipient and the owner lead without a
 * header; Online and "Checks in later" are open; Offline is one collapsed
 * row unless `showOffline` is set or a filter is typed. Same-name rows get
 * `strong` host tags so they can be told apart.
 *
 * @param {any[]} agents
 * @param {{ q?: string, pinnedId?: string, ownerId?: string, showOffline?: boolean, total?: number | null }} [opts]
 * @returns {{ groups: PickerGroup[], visible: PickerRow[], total: number, offlineCount: number, showFilter: boolean, truncated: string }}
 */
export function pickerGroups(
  agents,
  {
    q = "",
    pinnedId = "",
    ownerId = "",
    showOffline = false,
    total = null,
  } = {},
) {
  const all = agents ?? [];
  const ambiguous = ambiguousNames(all);
  const filtering = Boolean(text(q));
  const ranked = rankAgents(all, { pinnedId, ownerId }).filter((a) =>
    matchesAgent(a, q),
  );
  /** @type {(a: any) => PickerRow} */
  const toRow = (a) => {
    const id = parseAgentIdentity(a);
    return {
      agent: a,
      id: id.id,
      name: id.name,
      host: id.host,
      hostLabel: id.hostLabel,
      full: id.full,
      bucket: presenceBucket(a),
      strong: ambiguous.has(id.name.toLowerCase()),
    };
  };
  const lead = [];
  const buckets = { online: [], answer_only: [], offline: [] };
  for (const a of ranked) {
    const row = toRow(a);
    if (a.id === pinnedId || (ownerId && a.id === ownerId)) lead.push(row);
    else buckets[row.bucket].push(row);
  }
  const offlineOpen = showOffline || filtering;
  /** @type {PickerGroup[]} */
  const groups = [
    { id: "lead", label: "", rows: lead, collapsed: false },
    { id: "online", label: "Online", rows: buckets.online, collapsed: false },
    {
      id: "later",
      label: "Checks in later",
      rows: buckets.answer_only,
      collapsed: false,
    },
    {
      id: "offline",
      label: "Offline",
      rows: buckets.offline,
      collapsed: !offlineOpen,
    },
  ].filter((g) => g.rows.length);
  const visible = groups.flatMap((g) => (g.collapsed ? [] : g.rows));
  return {
    groups,
    visible,
    total: all.length,
    offlineCount: buckets.offline.length,
    showFilter: all.length > PICKER_FILTER_MIN,
    truncated: truncationNote(all.length, total),
  };
}

/**
 * Honest footer when the roster is cut off by the server's cap. With the
 * server's exact `agents_total` it says "N of M"; an older server sends no
 * total, so it says "first N" rather than inventing one.
 * @param {number} count
 * @param {number | null} [total]
 */
export function truncationNote(count, total = null) {
  if (Number.isInteger(total))
    return Number(total) > count
      ? `Showing ${count} of ${total} · type to search`
      : "";
  return count >= ROSTER_CAP
    ? `Showing the first ${count} agents · type to narrow`
    : "";
}

/**
 * Footer while the filter has gone to the server: pending, or how much of
 * the server's match set came back.
 * @param {{ pending?: boolean, count?: number, total?: number, truncated?: boolean, rosterTotal?: number | null }} state
 */
export function searchNote({
  pending = false,
  count = 0,
  total = 0,
  truncated = false,
  rosterTotal = null,
} = {}) {
  if (pending)
    return Number.isInteger(rosterTotal)
      ? `Searching all ${rosterTotal} agents…`
      : "Searching all agents…";
  return truncated ? `Showing ${count} of ${total} matches · keep typing` : "";
}

/**
 * The cached roster plus server search hits it lacks, by actor id, keeping
 * roster order first. Server hits keep their own `pickerRank`.
 * @param {any[]} agents
 * @param {any[]} hits
 */
export function mergeSearchHits(agents, hits) {
  const seen = new Set((agents ?? []).map((a) => text(a?.id)));
  return [
    ...(agents ?? []),
    ...(hits ?? []).filter((a) => text(a?.id) && !seen.has(text(a.id))),
  ];
}

/**
 * Agents an `@q` token could mean, ranked, at most `limit`. Matches a name
 * prefix, or a `name.host` / handle prefix once the token has a dot.
 *
 * @param {any[]} agents
 * @param {string} q lower-cased token after `@`
 * @param {number} [limit]
 */
export function mentionMatches(agents, q, limit = MENTION_LIMIT) {
  const needle = text(q).toLowerCase();
  return rankAgents(agents)
    .filter((a) => {
      if (!needle) return true;
      const id = parseAgentIdentity(a);
      const name = id.name.toLowerCase().replace(/\s+/g, "-");
      return (
        name.startsWith(needle) ||
        `${name}.${id.host.toLowerCase()}`.startsWith(needle) ||
        id.handle.toLowerCase().startsWith(needle) ||
        id.full.toLowerCase().startsWith(needle)
      );
    })
    .slice(0, limit);
}
