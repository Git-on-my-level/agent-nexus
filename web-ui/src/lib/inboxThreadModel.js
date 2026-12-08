/**
 * Pure presentation helpers for the threaded Inbox: mailboxes, the turn
 * grammar (one dot plus a few quiet words say whose move it is), row cues,
 * the timeline fold, proposal options, snooze presets and @mentions.
 * No I/O and no DOM, so every rule here is unit-tested.
 */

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
  answer_only: { dot: "is-ring", label: "answers on next check-in" },
  offline: { dot: "is-danger", label: "bridge offline" },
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
  return PRESENCE[agent?.wake_state] ?? PRESENCE.offline;
}

export function agentName(agent) {
  return (
    text(agent?.display) || text(agent?.id).replace(/^actor:/, "") || "agent"
  );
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

/**
 * Whose move it is while a thread waits on an agent.
 * @returns {{ dot: string, row: string, head: string, tone: string, since: number }}
 */
export function waitState(thread, now = Date.now()) {
  const owner = thread?.owner_agent;
  const name = agentName(owner);
  const host = text(thread?.delivery?.target_host || owner?.host);
  const state = text(thread?.delivery?.state);
  const started = ms(
    thread?.delivery?.started_at || owner?.active_run?.started_at,
  );
  if (state === "running" || (!state && owner?.active_run)) {
    const since = Number.isFinite(started) ? started : now;
    return {
      dot: "is-live",
      row: `working ${duration(now - since)}`,
      head: `${name} is working`,
      tone: "ok",
      since,
    };
  }
  if (
    state === "queued" ||
    state === "offline" ||
    owner?.wake_state === "offline"
  )
    return {
      dot: "is-danger",
      row: "queued, bridge offline",
      head: `Queued until ${host || "the bridge"} reconnects`,
      tone: "danger",
      since: 0,
    };
  if (state === "failed")
    return {
      dot: "is-danger",
      row: "delivery failed",
      head: `Could not reach ${name}`,
      tone: "danger",
      since: 0,
    };
  if (owner?.wake_state === "answer_only")
    return {
      dot: "is-ring",
      row: "delivered, answers on check-in",
      head: `Delivered, ${name} checks in soon`,
      tone: "",
      since: 0,
    };
  return {
    dot: "is-ring",
    row: "delivered",
    head: `Delivered to ${name}`,
    tone: "",
    since: 0,
  };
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
  const m = pre.match(/(?:^|\s)@([\w-]*)$/);
  return m
    ? { q: m[1].toLowerCase(), start: pre.length - m[1].length - 1 }
    : null;
}

/** Agent ids @mentioned in text, excluding `exceptId`. */
export function mentionedAgentIds(body, agents, exceptId = "") {
  const out = [];
  for (const a of agents ?? []) {
    const name = agentName(a).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    if (
      a.id !== exceptId &&
      new RegExp(`@${name}\\b`, "i").test(String(body ?? ""))
    )
      out.push(a.id);
  }
  return out;
}

/** In-place confirmation after a reply or pick lands. */
export function deliveredCopy(agent) {
  const name = agentName(agent);
  const host = text(agent?.host);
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
