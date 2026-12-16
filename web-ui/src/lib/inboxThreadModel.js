/**
 * Pure presentation helpers for the threaded Inbox: mailboxes, the turn
 * grammar (one dot plus a few quiet words say whose move it is), row cues,
 * the timeline fold, proposal options, snooze presets and @mentions.
 * No I/O and no DOM, so every rule here is unit-tested.
 */

import {
  ambiguousNames,
  compactHost,
  parseAgentIdentity,
  shortHost,
} from "./agentIdentity.js";
import { headline } from "./headline.js";
import { mootNotice } from "./inboxMoot.js";
import {
  bylineTime,
  clockLabel,
  listTime,
  upcomingLabel,
  weekdayLabel,
} from "./time/inboxTime.js";

const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

export const MAILBOX_META = {
  inbox: { label: "Inbox", icon: "inbox", empty: "Inbox is clear." },
  waiting: {
    label: "Waiting",
    icon: "clock",
    empty: "Nothing is waiting on an agent.",
  },
  snoozed: { label: "Snoozed", icon: "moon", empty: "Nothing is snoozed." },
  done: { label: "Done", icon: "done", empty: "Nothing resolved yet." },
};

export const MAILBOX_ORDER = ["inbox", "waiting", "snoozed", "done"];

export const PRESENCE = {
  online: { dot: "is-accent", label: "online" },
  // A standing webhook wakes the agent; it is online without a local bridge.
  online_webhook: { dot: "is-accent", label: "online · webhook" },
  answer_only: { dot: "is-ring", label: "answers on next check-in" },
  // Offline is quiet (a hollow dot), not an alarm: red is reserved for a
  // thread that is actually blocked.
  offline: { dot: "is-off", label: "bridge offline" },
};

export const EMPTY_COUNTS = Object.freeze({
  inbox: 0,
  waiting: 0,
  snoozed: 0,
  done: 0,
  waiting_active: 0,
});

/** @param {unknown} v */
const text = (v) => String(v ?? "").trim();

export function mailboxLabel(mailbox) {
  return MAILBOX_META[mailbox]?.label ?? "Inbox";
}

export function normalizeMailbox(value) {
  return MAILBOX_META[value] ? value : "inbox";
}

/** @param {any} counts */
export function normalizeCounts(counts) {
  const out = { ...EMPTY_COUNTS };
  for (const key of Object.keys(out)) {
    const n = Number(counts?.[key]);
    out[key] = Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  }
  return out;
}

/** Sum per-workspace counts (hosted unified view). */
export function sumCounts(list) {
  const out = { ...EMPTY_COUNTS };
  for (const counts of list ?? []) {
    const c = normalizeCounts(counts);
    for (const key of Object.keys(out)) out[key] += c[key];
  }
  return out;
}

/** @param {any} agent */
export function presenceOf(agent) {
  if (agent?.wake_state === "online" && agent?.wake_transport === "webhook")
    return PRESENCE.online_webhook;
  return PRESENCE[agent?.wake_state] ?? PRESENCE.offline;
}

/**
 * The full display (`claude on build-node-01`). Kept for back-compat with
 * legacy @mention matching and search; visual surfaces use `agentLabel`.
 */
export function agentName(agent) {
  return (
    text(agent?.display) || text(agent?.id).replace(/^actor:/, "") || "agent"
  );
}

/** The short name a visual surface shows (`claude`), host stripped once. */
export function agentLabel(agent) {
  return agent ? parseAgentIdentity(agent).name : "agent";
}

export function initials(name) {
  const parts = text(name)
    .split(/[\s._@-]+/)
    .filter(Boolean);
  if (!parts.length) return "?";
  const first = parts[0][0] ?? "";
  const second = parts.length > 1 ? (parts[1][0] ?? "") : "";
  return (first + second).toUpperCase();
}

function ms(iso) {
  const t = Date.parse(text(iso));
  return Number.isFinite(t) ? t : NaN;
}

/** Compact list time and byline time; formatting lives in $lib/time. */
export const relTime = listTime;
export const stampTime = bylineTime;

export function duration(msValue) {
  const s = Math.max(0, Math.floor(msValue / 1000));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${m % 60}m`;
}

/** Deadline cue: "due Thu 12:00" ahead, "overdue 2h" behind, "" without one. */
export function deadlineCue(decideBy, now = Date.now()) {
  const t = ms(decideBy);
  if (!Number.isFinite(t)) return null;
  if (t < now) return { text: `overdue ${duration(now - t)}`, tone: "danger" };
  const when = upcomingLabel(t, now);
  return { text: `due ${when}`, tone: t - now < DAY ? "warn" : "" };
}

/** Human text for a wake failure code a host bridge reported. */
const WAKE_FAILURES = {
  runtime_unavailable: "the agent runtime could not start",
  runtime_failed: "the agent run exited with an error",
  runtime_auth_failed: "its runtime needs to sign in again",
  runtime_config_failed: "the host bridge runtime configuration failed",
};

export function wakeFailureText(reason) {
  const code = text(reason);
  return WAKE_FAILURES[code] || code || "delivery failed";
}

/** Delivery states core reports for a waiting thread (`inboxDelivery`). */
const DELIVERY_STATES = new Set([
  "running",
  "stalled",
  "idle",
  "failed",
  "queued",
  "offline",
  "delivered",
]);

/**
 * Whether core will re-wake this owner. Core states `retryable` on stalled,
 * idle and failed; a revoked owner is never retryable. A running wake the UI
 * downgraded to stalled locally (past `stale_at`) carries no flag, so it
 * stays retryable unless the owner is revoked.
 */
function canRetry(delivery, owner, { local = false } = {}) {
  if (text(owner?.lifecycle) === "revoked") return false;
  if (typeof delivery.retryable === "boolean") return delivery.retryable;
  return local;
}

/** Why there is no Retry / Nudge, in plain words for the header. */
function noRetryCopy(owner, name) {
  return text(owner?.lifecycle) === "revoked"
    ? `${name}'s access was revoked — reroute to another agent`
    : "Can't wake again from here — reroute to another agent";
}

/**
 * Whose move it is while a thread waits on an agent. `retry` names the
 * same-owner reroute action ("Retry" or "Nudge") only when core marks the
 * wake retryable; otherwise `noRetry` says why not. `waking` is a requested
 * wake not yet claimed by an online owner. A running wake past its
 * `stale_at` reads as stalled locally, so a dead bridge shows without a
 * refetch. "Working" is claimed only for a run attributed to this thread's
 * wake (claimed, with a `stale_at`); any other live run is "busy elsewhere".
 * A state the UI cannot read is "Status unavailable", never "Delivered".
 * @returns {{ dot: string, row: string, head: string, tone: string, since: number, retry?: string, noRetry?: string, waking?: boolean, elsewhere?: boolean, unavailable?: boolean, saved?: boolean, retryHint?: string, reason?: string, code?: string, host?: string, failedAt?: string }}
 */
export function waitState(thread, now = Date.now()) {
  const owner = thread?.owner_agent;
  const delivery = thread?.delivery ?? {};
  const name = agentLabel(owner);
  const host = text(delivery.target_host || owner?.host);
  let state = text(delivery.state);
  const wake = text(delivery.wake_status);
  const started = ms(delivery.started_at || owner?.active_run?.started_at);
  const staleAt = ms(delivery.stale_at);
  let local = false;
  if (state === "running" && Number.isFinite(staleAt) && now > staleAt) {
    state = "stalled";
    local = true;
  }
  const live = state === "running" || (!state && owner?.active_run);
  // Core sets `stale_at` only for a run it attributes to this thread's wake.
  const attributed = wake === "claimed" || Number.isFinite(staleAt);
  if (live && attributed) {
    const since = Number.isFinite(started) ? started : now;
    return {
      dot: "is-live",
      row: `working ${duration(now - since)}`,
      head: `${name} is working`,
      tone: "ok",
      since,
    };
  }
  if (live) {
    // The owner is running, but not on this thread's wake: say so plainly.
    const queued = wake === "requested" || wake === "pending";
    return {
      dot: "is-ring",
      row: queued ? "busy elsewhere · queued" : "busy elsewhere",
      head: `${name} is busy elsewhere`,
      tone: "",
      since: 0,
      elsewhere: true,
      ...(wake === "completed"
        ? { reason: "Its last wake here finished without a reply." }
        : queued
          ? { reason: "Your message is queued for its next run." }
          : {}),
    };
  }
  if (state === "stalled" || state === "idle") {
    const stalled = state === "stalled";
    const retry = canRetry(delivery, owner, { local });
    return {
      dot: stalled ? "is-danger" : "is-ring",
      row: stalled ? "no result from host" : "finished without replying",
      head: stalled
        ? `No result from ${host || name}`
        : `${name} finished without replying`,
      tone: stalled ? "danger" : "warn",
      since: 0,
      ...(retry
        ? { retry: stalled ? "Retry" : "Nudge" }
        : { noRetry: noRetryCopy(owner, name) }),
    };
  }
  if (state === "failed") return failedWait(delivery, owner, name, host);
  if (wake === "requested" && owner?.wake_state === "online")
    return {
      dot: "is-live",
      row: "waking",
      head: `Waking ${name}`,
      tone: "ok",
      since: 0,
      waking: true,
    };
  // No live wake target, but the agent is still seen: the thread is not
  // blocked, it is read on the agent's next check-in. Neutral, never red.
  if (owner?.wake_state === "answer_only")
    return {
      dot: "is-ring",
      row: "reads on check-in",
      head:
        text(thread?.delivery?.reason) || "Delivered — reads on next check-in",
      tone: "",
      since: 0,
    };
  // Red only when the agent is actually gone.
  if (state === "offline" || owner?.wake_state === "offline")
    return {
      dot: "is-danger",
      row: "queued · offline",
      head: `Queued until ${host || "the bridge"} reconnects`,
      tone: "danger",
      since: 0,
    };
  if (state === "queued")
    return {
      dot: "is-ring",
      row: "queued",
      head: `Queued for ${name}`,
      tone: "",
      since: 0,
    };
  if (state === "delivered" || (!state && owner?.wake_state === "online"))
    return {
      dot: "is-ring",
      row: "delivered",
      head: `Delivered to ${name}`,
      tone: "",
      since: 0,
    };
  // Unknown state, or nothing core or the roster can vouch for.
  return {
    dot: "is-ring",
    row: "status unavailable",
    head: "Status unavailable",
    tone: "",
    since: 0,
    unavailable: true,
    ...(DELIVERY_STATES.has(state) ? {} : { reason: text(delivery.reason) }),
  };
}

/**
 * A failed wake: the reply itself is saved in the thread (`saved`); only the
 * agent did not pick it up. `retry` re-wakes the same owner and never
 * re-posts the message, which `retryHint` says.
 */
function failedWait(delivery, owner, name, host) {
  const code = text(delivery.failure_reason);
  const on = host ? ` on ${shortHost(host)}` : "";
  const auth = code === "runtime_auth_failed";
  return {
    dot: "is-danger",
    row: auth ? "needs sign-in" : "didn't pick up",
    head: auth
      ? `${name}${on} needs sign-in`
      : `${name} didn't pick up your reply`,
    tone: "danger",
    since: 0,
    saved: true,
    code,
    host,
    reason: code ? wakeFailureText(code) : "",
    failedAt: text(delivery.failed_at || delivery.finished_at),
    retryHint: `Wakes ${name}${on} again. Doesn't re-post your message.`,
    ...(canRetry(delivery, owner) ? { retry: "Retry wake" } : {}),
  };
}

/** An agent's compact host label (`dev-workstation`), or "". */
export function agentHostLabel(agent, peers = null) {
  const { host } = parseAgentIdentity(agent ?? {});
  return host
    ? (peers?.get(host) ?? compactHost(host, agent?.host_display))
    : "";
}

/** Whether choosing `agent` needs its host to tell it from another one. */
export function nameClashes(agent, current = null, agents = []) {
  const { name } = parseAgentIdentity(agent ?? {});
  const same = (a) =>
    a && a.id !== agent?.id && parseAgentIdentity(a).name === name;
  return same(current) || (agents ?? []).some(same);
}

/**
 * Label for choosing `agent` over `current`: the bare name, plus the compact
 * host when the name alone would not tell them apart (`claude on
 * dev-workstation`).
 */
export function agentChoiceLabel(
  agent,
  current = null,
  agents = [],
  peers = null,
) {
  const { name } = parseAgentIdentity(agent ?? {});
  const host = agentHostLabel(agent, peers);
  return nameClashes(agent, current, agents) && host
    ? `${name} on ${host}`
    : name;
}

/** The single highest-priority cue for an Inbox row, or null. */
export function rowCue(thread, now = Date.now()) {
  if (thread?.owner_agent?.wake_state === "offline")
    return { text: "bridge offline", tone: "danger" };
  const due = deadlineCue(thread?.decide_by, now);
  if (due?.tone === "danger") return due;
  if (thread?.stakes?.irreversible)
    return { text: "irreversible", tone: "danger" };
  if (due) return due;
  if (text(thread?.stakes?.cost))
    return { text: text(thread.stakes.cost), tone: "warn" };
  if (mootNotice(thread)) return { text: "possibly moot", tone: "warn" };
  if (thread?.has_open_proposal) return { text: "needs a decision", tone: "" };
  const blocks = Number(thread?.blocks_count) || 0;
  if (blocks > 0) return { text: `blocks ${blocks}`, tone: "warn" };
  return null;
}

/** Quiet second line for a row in its mailbox: { text, tone, dot }. */
export function rowMeta(thread, now = Date.now()) {
  switch (thread?.mailbox) {
    case "waiting": {
      const w = waitState(thread, now);
      return { text: w.row, tone: w.tone, dot: w.dot };
    }
    case "snoozed": {
      const t = ms(thread.snoozed_until);
      return {
        text: Number.isFinite(t)
          ? `until ${stampTime(thread.snoozed_until, now)}`
          : "snoozed",
        tone: "",
        dot: "",
      };
    }
    case "done":
      return { text: "resolved", tone: "", dot: "" };
    default: {
      const cue = rowCue(thread, now);
      return {
        text: cue?.text ?? "",
        tone: cue?.tone ?? "",
        dot: thread?.unread ? "is-accent" : "",
      };
    }
  }
}

/** Client-side search and filters (unified mode merges workspaces locally). */
export function matchesThread(thread, { q = "", filters = {} } = {}) {
  const needle = text(q).toLowerCase();
  if (needle) {
    const hay = [
      thread?.subject,
      agentName(thread?.owner_agent),
      thread?.subject_item?.title,
      thread?.workspace?.label,
      thread?.last_preview,
    ]
      .map(text)
      .join(" ")
      .toLowerCase();
    if (!hay.includes(needle)) return false;
  }
  if (filters.unread && !thread?.unread) return false;
  if (filters.proposal && !thread?.has_open_proposal) return false;
  if (filters.blocked && thread?.owner_agent?.wake_state !== "offline")
    return false;
  return true;
}

export function filtersOn(filters) {
  return Object.values(filters ?? {}).some(Boolean);
}

/** Newest activity first; ties break on thread id for a stable order. */
export function sortThreads(rows) {
  return [...rows].sort((a, b) => {
    const d = (ms(b.last_activity_at) || 0) - (ms(a.last_activity_at) || 0);
    return d || text(a.thread_id).localeCompare(text(b.thread_id));
  });
}

export function isOpenProposal(entry) {
  return (
    entry?.kind === "proposal" &&
    !text(entry.superseded_by) &&
    (text(entry.status) || "open") === "open"
  );
}

export function openProposal(entries) {
  return (entries ?? []).find(isOpenProposal) ?? null;
}

const isHuman = (actor) => actor?.kind === "human";

/**
 * Where the reader starts: just before the latest agent message that leads
 * up to the open proposal (or the end). Earlier turns fold into the summary.
 */
export function cutIndex(entries) {
  const list = entries ?? [];
  const op = list.findIndex(isOpenProposal);
  const end = op >= 0 ? op : list.length;
  for (let i = end - 1; i >= 0; i -= 1)
    if (list[i]?.kind === "message" && !isHuman(list[i].actor)) return i;
  return op >= 0 ? op : 0;
}

/** @returns {{ collapsible: boolean, hidden: number, start: number }} */
export function timelineFold(entries, expanded = false) {
  const list = entries ?? [];
  const cut = cutIndex(list);
  const hidden = list
    .slice(0, cut)
    .filter((e) => e.kind === "message" || e.kind === "proposal").length;
  const collapsible = cut >= 2 && hidden >= 2;
  return { collapsible, hidden, start: collapsible && !expanded ? cut : 0 };
}

/** A message and the proposal right after it are one turn: same author, within a minute. */
export function sameTurn(message, proposal) {
  if (message?.kind !== "message" || proposal?.kind !== "proposal")
    return false;
  if (text(proposal.superseded_by)) return false;
  if (text(message.actor?.id) !== text(proposal.actor?.id)) return false;
  return (
    Math.abs((ms(message.created_at) || 0) - (ms(proposal.created_at) || 0)) <=
    MIN
  );
}

export function proposalVerb(entry) {
  if (text(entry?.superseded_by)) return "proposed";
  if (Number(entry?.revision) > 1) return "revised the proposal";
  return isOpenProposal(entry) ? "needs your call" : "asked";
}

function optionFrom(item) {
  if (typeof item === "string")
    return { label: item, detail: "", recommended: false };
  return {
    label: text(
      item?.label ||
        item?.title ||
        item?.text ||
        item?.option ||
        item?.response_text,
    ),
    detail: text(
      item?.detail || item?.description || item?.rationale || item?.consequence,
    ),
    recommended: Boolean(item?.recommended || item?.is_recommended),
  };
}

/** Options to pick from, tolerant of the shapes core may send. */
export function proposalOptions(proposal) {
  let options = (Array.isArray(proposal?.proposals) ? proposal.proposals : [])
    .map(optionFrom)
    .filter((o) => o.label);
  const rec = optionFrom(proposal?.recommendation ?? "");
  if (!options.length) {
    const alts = (
      Array.isArray(proposal?.alternatives) ? proposal.alternatives : []
    )
      .map(optionFrom)
      .filter((o) => o.label);
    options = rec.label ? [{ ...rec, recommended: true }, ...alts] : alts;
  } else if (!options.some((o) => o.recommended) && rec.label) {
    const hit = options.find((o) => o.label === rec.label);
    if (hit) hit.recommended = true;
  }
  return options.slice(0, 9);
}

/** Stakes line items with tone. */
export function stakesItems(stakes) {
  const out = [];
  if (!stakes) return out;
  if (stakes.irreversible) out.push({ text: "Irreversible", tone: "danger" });
  if (text(stakes.cost)) out.push({ text: text(stakes.cost), tone: "warn" });
  return out;
}

/** Snooze choices with real instants (local time). */
export function snoozePresets(now = Date.now()) {
  const d = new Date(now);
  const at = (base, days, hour) => {
    const x = new Date(base);
    x.setDate(x.getDate() + days);
    x.setHours(hour, 0, 0, 0);
    return x;
  };
  const evening = at(d, 0, 18);
  const later =
    evening.getTime() - now > HOUR ? evening : new Date(now + 3 * HOUR);
  const tomorrow = at(d, 1, 9);
  const toMonday = (8 - d.getDay()) % 7 || 7;
  const monday = at(d, toMonday, 9);
  const clock = (x) => clockLabel(x.getTime());
  return [
    {
      id: "later",
      label: "Later today",
      sub: clock(later),
      icon: "sun",
      until: later.toISOString(),
    },
    {
      id: "tomorrow",
      label: "Tomorrow morning",
      sub: clock(tomorrow),
      icon: "moon",
      until: tomorrow.toISOString(),
    },
    {
      id: "week",
      label: "Next week",
      sub: `${weekdayLabel(monday.getTime(), "long")}, ${clock(monday)}`,
      icon: "clock",
      until: monday.toISOString(),
    },
  ];
}

/** The @token being typed at the caret, or null. */
export function mentionQuery(value, caret) {
  const pre = String(value ?? "").slice(0, caret ?? String(value ?? "").length);
  const m = pre.match(/(?:^|\s)@([\w.-]*)$/);
  return m
    ? { q: m[1].toLowerCase(), start: pre.length - m[1].length - 1 }
    : null;
}

const escapeRe = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/** `@token` in `body`, not followed by more of a handle (`@claude.host`). */
function mentions(body, token) {
  const t = text(token);
  if (!t) return false;
  return new RegExp(
    `(^|[^\\w])@${escapeRe(t)}(?=$|[^\\w.-]|[.-](?![\\w-]))`,
    "i",
  ).test(String(body ?? ""));
}

/**
 * Agent ids @mentioned in text, excluding `exceptId`. Matches the inserted
 * handle (`@claude`, or `@claude.build-node-01` when the name repeats
 * across hosts), the server handle, or the legacy `@full display`.
 */
export function mentionedAgentIds(body, agents, exceptId = "") {
  const out = [];
  const ambiguous = ambiguousNames(agents);
  for (const a of agents ?? []) {
    if (a.id === exceptId) continue;
    const id = parseAgentIdentity(a);
    const tokens = [id.handle, agentName(a)];
    if (id.host) tokens.push(`${id.name.replace(/\s+/g, "-")}.${id.host}`);
    if (!ambiguous.has(id.name.toLowerCase()))
      tokens.push(id.name.replace(/\s+/g, "-"));
    if (tokens.some((t) => mentions(body, t))) out.push(a.id);
  }
  return out;
}

const plain = (v) =>
  text(v)
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();

/**
 * Agents often open a thread's first message with its subject as a heading
 * or bold line, which repeats the reader's title verbatim. Drop that one
 * line (render-time only; the stored body is untouched).
 */
export function stripSubjectEcho(body, subject) {
  const source = String(body ?? "");
  const want = plain(subject);
  if (!want) return source;
  const m = source.match(
    /^\s*(?:#{1,6}\s+(.+?)\s*#*|\*\*(.+?)\*\*:?|__(.+?)__:?)\s*(?:\n|$)/,
  );
  if (!m || plain(m[1] ?? m[2] ?? m[3]) !== want) return source;
  return source.slice(m[0].length).replace(/^\s*\n/, "");
}

/**
 * A subject (a ruling proposal's, often) can be the whole opening paragraph
 * of the ask. Drop that paragraph when it says exactly the title, or the
 * title's text when the paragraph opens with it, so the same sentences are
 * not read twice back to back. A subject too long for a title shows as its
 * `headline`, so the body keeps it in full. Render-time only.
 */
export function stripLeadEcho(prose, subject) {
  const source = String(prose ?? "");
  const want = plain(subject);
  if (!want || headline(subject).cut) return source;
  const m = source.match(
    /^(\s*)([^\n]+(?:\n(?!\s*\n)[^\n]*)*)\s*(?:\n\s*\n|$)/,
  );
  if (!m) return source;
  const paraStart = m[1].length;
  const para = m[2];
  const lead = plain(para);
  if (lead === want) return source.slice(m[0].length);
  // A long title the paragraph opens with: keep only what follows it.
  if (want.length >= 60 && lead.startsWith(`${want} `)) {
    const rest = trimLead(para, text(subject));
    if (rest !== null)
      return `${rest}${source.slice(paraStart + para.length)}`.trimStart();
  }
  return source;
}

function trimLead(paragraph, subject) {
  const para = paragraph.trimStart();
  if (!para.toLowerCase().startsWith(subject.toLowerCase())) return null;
  const tail = para.slice(subject.length);
  if (tail && !/^([\s.,:;—–]|-(?=\s))/.test(tail)) return null;
  return tail.replace(/^[\s.,:;—–-]+/, "");
}

/**
 * Does a heading say the same as the thread's subject, by the same rule as
 * `stripSubjectEcho`? Then the reader's title already says it.
 */
export function echoesSubject(heading, subject) {
  const want = plain(subject);
  return Boolean(want) && plain(heading) === want;
}

/** In-place confirmation after a reply or pick lands. */
export function deliveredCopy(agent, peers = null) {
  const name = parseAgentIdentity(agent ?? {}).name;
  const host = agentHostLabel(agent, peers);
  const on = host ? ` on ${host}` : "";
  if (agent?.wake_state === "offline")
    return {
      text: `Queued for ${name} until ${host || "its bridge"} reconnects. Moved to Waiting.`,
      tone: "warn",
    };
  if (agent?.wake_state === "answer_only")
    return {
      text: `Delivered to ${name}${on}, who answers on the next check-in. Moved to Waiting.`,
      tone: "",
    };
  return { text: `Sent to ${name}${on}. Moved to Waiting.`, tone: "" };
}

/**
 * A workspace's state word and tooltip for the rail, as its source reports
 * them (`state_label`, `state_title`). A cached read with no word of its own
 * reads as plain "cached"; a live one has none.
 *
 * @param {any} info the workspace's `perWorkspace` entry
 * @returns {{ label: string, title: string }}
 */
export function workspaceStateLabel(info) {
  const label = text(info?.state_label);
  const title = text(info?.state_title);
  if (label) return { label, title };
  if (info?.source === "cached")
    return { label: "cached", title: title || "Showing last known threads" };
  return { label: "", title: "" };
}

/** Next row after `currentKey` that still belongs in `mailbox`, wrapping once. */
export function nextRowKey(rows, currentKey, mailbox) {
  const i = rows.findIndex((r) => r.key === currentKey);
  const here = (r) => r.mailbox === mailbox && r.key !== currentKey;
  const hit =
    rows.slice(i + 1).find(here) || rows.slice(0, Math.max(i, 0)).find(here);
  return hit ? hit.key : "";
}

export function rowKey(workspaceKey, threadId) {
  return `${text(workspaceKey)}|${text(threadId)}`;
}

export function splitRowKey(key) {
  const s = text(key);
  const i = s.lastIndexOf("|");
  return i < 0
    ? { workspaceKey: "", threadId: s }
    : { workspaceKey: s.slice(0, i), threadId: s.slice(i + 1) };
}

/** The reader's last persisted message in a thread's entries, or null. */
export function lastHumanMessage(entries) {
  const list = entries ?? [];
  for (let i = list.length - 1; i >= 0; i -= 1) {
    const e = list[i];
    if (e?.kind === "message" && e.actor?.kind === "human") return e;
  }
  return null;
}

/**
 * The persisted reply `draft` would post again word for word, or null. A
 * restored or re-typed draft that matches is almost always a double post.
 * Stops at any intervening agent message so a legitimate repeated short
 * reply in a later turn (e.g. "ok" after the agent answered) is not blocked.
 */
export function repeatsLastReply(draft, entries) {
  const want = text(draft);
  if (!want) return null;
  const list = entries ?? [];
  for (let i = list.length - 1; i >= 0; i -= 1) {
    const e = list[i];
    if (e?.kind !== "message") continue;
    if (e.actor?.kind !== "human") return null;
    return text(e.body) === want ? e : null;
  }
  return null;
}
