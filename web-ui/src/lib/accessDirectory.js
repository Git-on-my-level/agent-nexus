import { requestedGrants } from "$lib/accessGrant.js";
import {
  isPersonaActive,
  personaKind,
  personaLastUsed,
} from "$lib/accessPersonas.js";
import {
  ADAPTER_NAMES,
  GRANTS,
  grantInfo,
  principalGrants,
} from "$lib/authAdminModel.js";

/**
 * The Access page's agent directory: every agent on every live host as one
 * flat list, so a reader can find one agent by name, host, permission or
 * state without opening seven host cards of personas.
 *
 * Grants come from the host roster (`agents[].grants`, present for human and
 * auth-admin readers). An older core, or a reader the roster withholds them
 * from, falls back to the principal inventory. When neither says, the entry
 * carries `grants: null`, and the page says it could not load them rather
 * than showing an agent as holding nothing.
 */

const DAY_MS = 24 * 60 * 60 * 1000;
export const PAGE_SIZE = 40;
const RECENT_PAGE_SIZE = 10;

export const TABS = Object.freeze([
  { key: "overview", label: "Overview" },
  { key: "active", label: "Active" },
  { key: "idle", label: "Idle" },
  { key: "archived", label: "Archived" },
]);

/** Permission filter choices, in the order the select lists them. */
export const PERMISSION_FILTERS = Object.freeze([
  { key: "", label: "Any permissions" },
  { key: "some", label: "Holds a permission" },
  ...GRANTS.slice()
    .reverse()
    .map((grant) => ({ key: grant.id, label: grant.label })),
  { key: "none", label: "No permissions" },
]);

const RISK_ORDER = { high: 0, moderate: 1 };

function text(value) {
  return String(value ?? "").trim();
}

/** Highest risk first, then catalogue order; unknown ids keep their place last. */
export function orderedGrants(ids = []) {
  const unique = [...new Set((ids ?? []).map(text).filter(Boolean))];
  const position = (id) => {
    const index = GRANTS.findIndex((grant) => grant.id === id);
    return index < 0 ? GRANTS.length : index;
  };
  return unique.sort(
    (a, b) =>
      (RISK_ORDER[grantInfo(a).risk] ?? 2) -
        (RISK_ORDER[grantInfo(b).risk] ?? 2) || position(a) - position(b),
  );
}

/** Pending, unexpired requests by the principal that asked. */
export function pendingRequestsByPrincipal(requests = [], now = Date.now()) {
  const byPrincipal = new Map();
  for (const request of requests ?? []) {
    if (!request || (request.status && request.status !== "pending")) continue;
    const expires = Date.parse(text(request.expires_at));
    if (Number.isFinite(expires) && expires <= now) continue;
    const id = text(request.principal_id);
    if (id && !byPrincipal.has(id)) byPrincipal.set(id, request);
  }
  return byPrincipal;
}

function entryStatus(agent, host, now) {
  if (agent.revoked_at) return "revoked";
  if (agent.archived_at) return "archived";
  if ((host?.excluded_names ?? []).includes(agent.name)) return "excluded";
  const state = text(agent.state);
  if (state === "waiting_on_human") return "waiting";
  if (state === "working" || agent.active_run) return "working";
  return isPersonaActive(agent, now) ? "active" : "idle";
}

export const STATUS_LABELS = Object.freeze({
  working: "Working",
  waiting: "Waiting on you",
  active: "Active",
  idle: "Idle",
  excluded: "Excluded",
  archived: "Archived",
  revoked: "Revoked",
});

/**
 * One entry per agent on a live host.
 *
 * @param {{ hosts?: any[], principals?: any[], requests?: any[], now?: number }} input
 */
export function buildAccessDirectory({
  hosts = [],
  principals = [],
  requests = [],
  now = Date.now(),
} = {}) {
  const principalById = new Map(
    (principals ?? []).map((principal) => [
      text(principal?.agent_id),
      principal,
    ]),
  );
  const pending = pendingRequestsByPrincipal(requests, now);
  const entries = [];
  for (const host of hosts ?? []) {
    if (!host || host.revoked_at) continue;
    for (const agent of host.agents ?? []) {
      if (!agent?.id) continue;
      const principal = principalById.get(agent.id);
      const grants = Array.isArray(agent.grants)
        ? orderedGrants(agent.grants)
        : principal
          ? orderedGrants(principalGrants(principal))
          : null;
      const kind = personaKind(agent, host);
      const status = entryStatus(agent, host, now);
      entries.push({
        id: agent.id,
        name: text(agent.name) || text(agent.handle) || agent.id,
        handle: text(agent.handle),
        actorId: text(agent.actor_id),
        host,
        hostId: host.id,
        hostSlug: text(host.slug),
        kind,
        adapter: kind === "adapter" || ADAPTER_NAMES.has(text(agent.name)),
        status,
        archived: status === "archived" || status === "revoked",
        active: status !== "excluded" && isPersonaActive(agent, now),
        lastUsed: personaLastUsed(agent),
        grants,
        request: pending.get(agent.id) ?? null,
        openAsks: Number(agent.open_asks_count) || 0,
        agent,
      });
    }
  }
  const seen = new Set(entries.map((entry) => entry.id));
  // Agents not on a live host still hold grants (including access.admin)
  // until revoked. Put them in the directory so the grant panel can open.
  for (const principal of principals ?? []) {
    const id = text(principal?.agent_id);
    if (
      !id ||
      seen.has(id) ||
      principal.principal_kind !== "agent" ||
      principal.revoked
    ) {
      continue;
    }
    const name = text(principal.username) || id;
    entries.push({
      id,
      name,
      handle: text(principal.username),
      actorId: text(principal.actor_id),
      host: null,
      hostId: "",
      hostSlug: "",
      kind: "standalone",
      adapter: ADAPTER_NAMES.has(name),
      status: "idle",
      archived: false,
      active: false,
      lastUsed: Number.NaN,
      grants: orderedGrants(principalGrants(principal)),
      request: pending.get(id) ?? null,
      openAsks: 0,
      agent: { id, name },
    });
    seen.add(id);
  }
  return entries;
}

/** Holds power, is asking for it, waits on a person, or was used today. */
export function isNotable(entry, now = Date.now()) {
  if (entry.archived) return Boolean(entry.grants?.length);
  return (
    Boolean(entry.grants?.length) ||
    Boolean(entry.request) ||
    entry.status === "waiting" ||
    entry.status === "working" ||
    entry.openAsks > 0 ||
    (Number.isFinite(entry.lastUsed) && now - entry.lastUsed <= DAY_MS)
  );
}

function inTab(entry, tab, now, hostScoped = false) {
  switch (tab) {
    case "archived":
      return entry.archived;
    case "active":
      return !entry.archived && entry.active;
    case "idle":
      return !entry.archived && !entry.active;
    default:
      // A host-scoped Overview should list every live agent on that host,
      // not only the notable slice the default Overview shows.
      return hostScoped ? !entry.archived : isNotable(entry, now);
  }
}

/** Case-insensitive match over name, handle, host and permission words. */
export function entryMatches(entry, query) {
  const needle = text(query).toLowerCase();
  if (!needle) return true;
  const hay = [
    entry.name,
    entry.handle,
    entry.hostSlug,
    entry.host?.display_name,
    entry.host?.hostname,
    ...(entry.grants ?? []).flatMap((id) => {
      const info = grantInfo(id);
      return [id, info.label, info.short];
    }),
  ];
  return hay.some((value) => text(value).toLowerCase().includes(needle));
}

function permissionMatches(entry, permission) {
  if (!permission) return true;
  if (entry.grants === null) return false;
  if (permission === "none") return entry.grants.length === 0;
  if (permission === "some") return entry.grants.length > 0;
  return entry.grants.includes(permission);
}

function filtered(entries, { query = "", hostId = "", permission = "" } = {}) {
  return entries.filter(
    (entry) =>
      (!hostId || entry.hostId === hostId) &&
      permissionMatches(entry, permission) &&
      entryMatches(entry, query),
  );
}

const byRecent = (a, b) =>
  (Number.isFinite(b.lastUsed) ? b.lastUsed : -Infinity) -
    (Number.isFinite(a.lastUsed) ? a.lastUsed : -Infinity) ||
  a.name.localeCompare(b.name) ||
  a.hostSlug.localeCompare(b.hostSlug);

function riskRank(entry) {
  const top = entry.grants?.[0];
  return top ? (RISK_ORDER[grantInfo(top).risk] ?? 2) : 3;
}

/** Counts per tab under the same search and filters the list uses. */
export function tabCounts(entries, filters = {}, now = Date.now()) {
  const pool = filtered(entries, filters);
  return Object.fromEntries(
    TABS.map((tab) => [
      tab.key,
      pool.filter((entry) =>
        inTab(
          entry,
          tab.key,
          now,
          tab.key === "overview" && Boolean(filters.hostId),
        ),
      ).length,
    ]),
  );
}

/**
 * The rows a tab shows, grouped. Overview splits the agents holding power
 * from the ones that are merely busy, so the security question ("who can
 * do what") reads as its own list; other tabs are one list by recency.
 *
 * @returns {{ key: string, label: string, entries: any[] }[]}
 */
export function directoryGroups(
  entries,
  tab = "overview",
  filters = {},
  now = Date.now(),
) {
  const rows = filtered(entries, filters).filter((entry) =>
    inTab(entry, tab, now, tab === "overview" && Boolean(filters.hostId)),
  );
  if (tab !== "overview") {
    return [{ key: tab, label: "", entries: rows.sort(byRecent) }];
  }
  const holding = rows
    .filter((entry) => entry.grants?.length)
    .sort((a, b) => riskRank(a) - riskRank(b) || byRecent(a, b));
  const busy = rows
    .filter((entry) => !entry.grants?.length)
    .sort(
      (a, b) =>
        Number(Boolean(b.request)) - Number(Boolean(a.request)) ||
        Number(b.status === "waiting") - Number(a.status === "waiting") ||
        byRecent(a, b),
    );
  // Every holder stays in view (that list is the security review); the busy
  // list shows its first ten so it cannot push hosts and people off a phone.
  return [
    { key: "holding", label: "Hold permissions", entries: holding },
    {
      key: "recent",
      label: "Active today or waiting",
      entries: busy,
      pageSize: RECENT_PAGE_SIZE,
    },
  ].filter((group) => group.entries.length);
}

/** "7 hosts · 576 agents · 91 active this week · 6 hold permissions". */
export function directorySummary(entries, hostCount) {
  const live = entries.filter((entry) => !entry.archived);
  const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;
  const holding = entries.filter((entry) => entry.grants?.length).length;
  return [
    plural(hostCount, "host"),
    plural(live.length, "agent"),
    `${live.filter((entry) => entry.active).length} active this week`,
    holding ? `${holding} ${holding === 1 ? "holds" : "hold"} permissions` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

/** Entries whose grants could not be read from either source. */
export function unknownGrantCount(entries) {
  return entries.filter((entry) => !entry.archived && entry.grants === null)
    .length;
}

/**
 * Other names on the same host, most recently used first: every one of them
 * runs with the same host key, so any of them could claim this name.
 */
export function hostNeighbours(entries, entry, limit = 3) {
  if (!entry?.hostId) {
    return { names: [], more: 0, total: 0 };
  }
  const others = entries
    .filter(
      (other) =>
        other.hostId === entry.hostId &&
        other.id !== entry.id &&
        !other.archived,
    )
    .sort(byRecent);
  return {
    names: others.slice(0, limit).map((other) => other.name),
    more: Math.max(0, others.length - limit),
    total: others.length,
  };
}

/** What a save changes, against the grants the reader saw. */
export function grantDiff(current = [], next = []) {
  const before = new Set(current ?? []);
  const after = new Set(next ?? []);
  return {
    added: orderedGrants([...after].filter((id) => !before.has(id))),
    removed: orderedGrants([...before].filter((id) => !after.has(id))),
  };
}

/** The grants a request asks for that the agent does not hold yet. */
export function requestAdds(request, held = []) {
  const have = new Set(held ?? []);
  return requestedGrants(request).filter((id) => !have.has(id));
}
