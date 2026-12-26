import { formatTimestamp } from "$lib/time/format.js";

/** Presentation only. Core owns work, freshness policy and every durable transition. */
export const PHASES = [
  "backlog",
  "ready",
  "in_progress",
  "blocked",
  "review",
  "done",
  "cancelled",
  "unknown",
];
export const PHASE_LABELS = {
  backlog: "Backlog",
  ready: "Ready",
  in_progress: "In progress",
  blocked: "Blocked",
  review: "In review",
  done: "Done",
  cancelled: "Cancelled",
  unknown: "Unknown",
};
export const label = (value) =>
  PHASE_LABELS[value] || String(value || "Unknown");

/**
 * A phase as one short lowercase word for a count ("3 blocked · 4 moving"),
 * as Watch's kid rows read.
 */
const PHASE_COUNT_WORDS = {
  backlog: "backlog",
  ready: "ready",
  in_progress: "moving",
  blocked: "blocked",
  review: "review",
  done: "done",
  cancelled: "cancelled",
};
export const countWord = (phase) =>
  PHASE_COUNT_WORDS[phase] || label(phase).toLowerCase();

export function safeSourceHref(value) {
  try {
    const url = new URL(value);
    return ["http:", "https:"].includes(url.protocol) &&
      !url.username &&
      !url.password
      ? url.href
      : "";
  } catch {
    return "";
  }
}

/**
 * Freshness as a reader would say it.
 *
 * The keys and tones are unchanged — callers filter on `.key` — but the labels
 * were internal vocabulary ("Fresh observation", "Stale evidence", "Freshness
 * unknown", "Refresh failed"), which describes our collection pipeline rather
 * than answering the reader's question: when did we last look, and can we
 * still reach the thing we looked at.
 */
// Not every failed read is unreachability; a reader that is not ready or a
// credential problem is local, and the badge should not blame the source.
const READ_ERROR_LABELS = {
  policy_denied: "Reader not ready",
  isolation_unavailable: "Reader not ready",
  configuration: "Reader not configured",
  invalid_output: "Reader output invalid",
  rate_limited: "Rate limited",
  permission: "Access denied",
  not_found: "Not found at source",
};

// Why a read failed, for a task page: the label above says what, this says
// what it means and what changes it.
const READ_ERROR_EXPLANATIONS = {
  policy_denied:
    "The reader for this source has no approved version yet, so nothing is read until an operator activates one (anx-observe jit-activate; see the runbook).",
  isolation_unavailable:
    "The sandbox that runs readers is not available on this host, so nothing is read.",
  configuration: "The reader for this source is not configured.",
  invalid_output: "The reader ran, but its output could not be understood.",
  rate_limited:
    "The source is rate limiting reads; the last good read is kept until it allows another.",
  permission: "The source refused access with the credentials configured.",
  not_found: "The source no longer has this item.",
};

export function readErrorExplanation(error) {
  if (!error) return "";
  if (typeof error === "string") return error;
  const code = String(error.code ?? "").trim();
  if (READ_ERROR_EXPLANATIONS[code]) return READ_ERROR_EXPLANATIONS[code];
  const message = String(error.message ?? "").trim();
  return message || code.replace(/_/g, " ");
}

export function freshness(
  { observedAt, staleAfter, error, status, sourceName } = {},
  now = Date.now(),
) {
  const named = String(sourceName ?? "").trim();
  if (error || status === "error") {
    const code = String(error?.code ?? "").toLowerCase();
    const cause = READ_ERROR_LABELS[code]
      ? READ_ERROR_LABELS[code]
      : named
        ? `Can't reach ${named}`
        : "Can't reach source";
    // A read that failed just now does not erase a good read minutes ago;
    // say both while the last good read is still within its window.
    const observed = Date.parse(observedAt);
    const deadline = Date.parse(staleAfter);
    const stillFresh =
      Number.isFinite(observed) &&
      Number.isFinite(deadline) &&
      deadline > now &&
      observed <= now;
    return {
      key: "error",
      label: stillFresh ? `${cause} · last good read kept` : cause,
      tone: "warn",
      // The failed read did not cost the reader anything yet.
      kept: stillFresh,
    };
  }
  const observed = Date.parse(observedAt);
  if (!Number.isFinite(observed) || observed > now + 60_000)
    return { key: "unknown", label: "Never checked", tone: "neutral" };
  const deadline = Date.parse(staleAfter);
  if (status === "stale" || (Number.isFinite(deadline) && deadline <= now))
    return { key: "stale", label: "Not checked lately", tone: "warn" };
  if (status === "fresh" || Number.isFinite(deadline)) {
    const when = formatTimestamp(observedAt);
    return {
      key: "fresh",
      label: when ? `Checked ${when}` : "Checked recently",
      tone: "ok",
    };
  }
  return { key: "unknown", label: "Never checked", tone: "neutral" };
}

export function workFreshness(work, now = Date.now()) {
  const f = work?.freshness ?? {};
  const observed = Date.parse(f.last_observed_at);
  const seconds = Number(f.stale_after_seconds);
  const deadline =
    Number.isFinite(observed) && seconds > 0
      ? new Date(observed + seconds * 1000).toISOString()
      : undefined;
  return freshness(
    {
      observedAt: f.last_observed_at,
      staleAfter: deadline,
      status: f.status,
      error: work?.refresh?.last_error,
      sourceName: work?.source ? sourceLabel(work.source) : "",
    },
    now,
  );
}

function sentenceCase(text) {
  const s = String(text ?? "").trim();
  return s ? s.charAt(0).toUpperCase() + s.slice(1) : s;
}

export function isNexusOwned(work) {
  return String(work?.source?.authority ?? "").toLowerCase() === "nexus";
}

export function taskDetailPath(work) {
  return `/initiatives/${encodeURIComponent(workKey(work))}`;
}

export function cardIdFromWork(work) {
  const ref = String(work?.ref ?? "").trim();
  if (ref) return ref;
  const handle = String(work?.handle ?? "").trim();
  return handle;
}

/**
 * Board-column order for a phase: same board together, then membership rank.
 * work.list itself stays recency; board views sort after fetch.
 */
export function sortWorkBoardItems(items) {
  return [...(Array.isArray(items) ? items : [])].sort((a, b) => {
    const board = String(a?.board_ref ?? "").localeCompare(
      String(b?.board_ref ?? ""),
    );
    if (board) return board;
    const rank = String(a?.rank ?? "").localeCompare(String(b?.rank ?? ""));
    if (rank) return rank;
    return String(workKey(a) ?? "").localeCompare(String(workKey(b) ?? ""));
  });
}

/**
 * The order an operator reads the task table in: what is stuck, then what is
 * moving, then what waits for review, then what could start. Closed work
 * (Done, Cancelled) is not in this list; the table folds it away.
 */
const ATTENTION_ORDER = [
  "blocked",
  "in_progress",
  "review",
  "ready",
  "backlog",
];
export const CLOSED_PHASES = new Set(["done", "cancelled"]);

export function isClosedWork(work) {
  return CLOSED_PHASES.has(String(work?.phase ?? ""));
}

function attentionRank(work) {
  const phase = String(work?.phase || "unknown");
  const index = ATTENTION_ORDER.indexOf(phase);
  if (index >= 0) return index;
  if (phase === "done") return ATTENTION_ORDER.length + 2;
  if (phase === "cancelled") return ATTENTION_ORDER.length + 3;
  // A phase Nexus has no name for still needs a look: after the known open
  // phases, before anything closed.
  return ATTENTION_ORDER.length + 1;
}

/**
 * Stable attention sort. Within a phase the incoming order (work.list is most
 * recently updated first) is kept.
 */
export function sortWorkByAttention(records) {
  return (Array.isArray(records) ? records : [])
    .map((work, index) => ({ work, index }))
    .sort(
      (a, b) =>
        attentionRank(a.work) - attentionRank(b.work) || a.index - b.index,
    )
    .map((entry) => entry.work);
}

/**
 * The identity of the thing a task mirrors: one GitHub issue read through two
 * connections is one item. Nexus-owned work has no source key.
 */
export function workSourceKey(work) {
  const source = work?.source ?? {};
  const authority = String(source.authority ?? "")
    .trim()
    .toLowerCase();
  const nativeId = String(source.native_id ?? "").trim();
  if (!authority || authority === "nexus" || !nativeId) return "";
  return `${authority}:${nativeId}`;
}

function lastGoodRead(work) {
  const observed = Date.parse(work?.freshness?.last_observed_at ?? "");
  return Number.isFinite(observed) ? observed : -Infinity;
}

/**
 * Which of several tasks mirroring one source item is the one to show: the one
 * whose reader works, then the one read most recently, then the oldest (the
 * first one registered).
 */
function canonicalRank(a, b) {
  const aFailing = workFreshness(a).key === "error" ? 1 : 0;
  const bFailing = workFreshness(b).key === "error" ? 1 : 0;
  if (aFailing !== bFailing) return aFailing - bFailing;
  const read = lastGoodRead(b) - lastGoodRead(a);
  if (read) return read;
  const created =
    (Date.parse(a?.created_at ?? "") || 0) -
    (Date.parse(b?.created_at ?? "") || 0);
  if (created) return created;
  return String(workKey(a) ?? "").localeCompare(String(workKey(b) ?? ""));
}

/**
 * Collapse tasks that share a source key to their canonical row.
 *
 * Returns the kept records (in their original order, at the canonical row's
 * position) and, per kept task key, the tasks folded into it.
 *
 * @returns {{ records: object[], folded: Record<string, object[]> }}
 */
export function dedupeWorkBySource(records) {
  const list = Array.isArray(records) ? records : [];
  const bySource = new Map();
  for (const work of list) {
    const key = workSourceKey(work);
    if (!key) continue;
    if (!bySource.has(key)) bySource.set(key, []);
    bySource.get(key).push(work);
  }
  const folded = {};
  const hidden = new Set();
  for (const group of bySource.values()) {
    if (group.length < 2) continue;
    const [keep, ...rest] = [...group].sort(canonicalRank);
    folded[workKey(keep)] = rest;
    for (const work of rest) hidden.add(work);
  }
  return {
    records: list.filter((work) => !hidden.has(work)),
    folded,
  };
}

export function phaseGroups(records) {
  const keys = [
    ...PHASES.filter((phase) => phase !== "unknown"),
    ...new Set(
      records
        .map((work) => work.phase || "unknown")
        .filter((phase) => !PHASES.includes(phase)),
    ),
    "unknown",
  ];
  return keys.map((key) => ({
    key,
    label: label(key),
    items: records.filter((work) => (work.phase || "unknown") === key),
  }));
}

export function workKey(work) {
  return work.ref || work.handle;
}
export function sourceLabel(source) {
  return (
    {
      nexus: "Managed here",
      github: "GitHub",
      forgejo: "Forgejo",
      gitea: "Gitea",
      multica: "Multica",
      git: "Git",
      ssh_git: "Git over SSH",
    }[source?.authority] ||
    source?.authority ||
    "Source unknown"
  );
}
/**
 * A connection named for a person: "github-main" under GitHub reads
 * "GitHub · main". The raw connection id stays available to copy where an
 * operator configures it; it is not a label.
 */
export function connectionName(source) {
  const label = sourceLabel(source);
  const authority = String(source?.authority ?? "").trim();
  let id = String(source?.connection_id ?? "").trim();
  if (!id) return label;
  if (authority && id.toLowerCase().startsWith(`${authority.toLowerCase()}-`))
    id = id.slice(authority.length + 1);
  const words = id.replace(/[-_]+/g, " ").trim();
  return words ? `${label} · ${words}` : label;
}
/** True when core answered 401 for a missing, invalid or expired token. */
export function isSessionExpired(error) {
  const status = Number(error?.status);
  const code = String(error?.body?.error?.code ?? "").toLowerCase();
  return (
    status === 401 ||
    code === "invalid_token" ||
    code === "auth_required" ||
    /token is invalid, expired, or revoked/i.test(String(error?.message ?? ""))
  );
}

export function errorMessage(error) {
  const raw =
    error instanceof Error
      ? error.message
      : String(error || "Unable to load workspace data.");
  if (isSessionExpired(error)) {
    return "Your session has expired. Sign in again to continue.";
  }
  // "anx-core request failed at same-origin: POST /x (400) - reason" — the
  // reason is the message; the transport prefix is log material.
  const transport = raw.match(
    /^anx-core request failed[^:]*:\s*[A-Z]+\s+\S+\s+\(\d{3}\)\s*-\s*(.+)$/s,
  );
  if (transport && transport[1].trim())
    return sentenceCase(transport[1].trim());
  return raw;
}

/**
 * Core's messages carry RFC 3339 instants ("next attempt at 2026-09-13T19:34:49Z").
 * A reader wants "next attempt in 4m".
 */
export function humanizeInstants(text) {
  return String(text ?? "").replace(
    /(\bat )?(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2}))/g,
    (match, at, instant) => {
      const when = formatTimestamp(instant);
      if (!when || when === instant) return match;
      // "at in 4m" is not English; a relative time carries its own preposition.
      const relative = /^(just now|yesterday|tomorrow)$|^in \d|\bago$/.test(
        when,
      );
      return relative || !at ? when : `${at}${when}`;
    },
  );
}
