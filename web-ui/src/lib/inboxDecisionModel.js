/**
 * Pure presentation and request rules for one Inbox proposal: the typed
 * options core projects (`entries[].options[]`), the ask's context
 * (situation, impact, recommendation, alternatives, loop facts, blocks,
 * typed refs) and the `POST /inbox/threads/{id}/decide` body. No I/O, no
 * DOM; every rule is unit-tested.
 *
 * Two execution modes:
 *   agent_wake   the answer wakes the agent that asked (a reply).
 *   core_action  core itself applies the option (approve or deny access,
 *                retire, snooze or hand off a loop) and the thread moves
 *                straight to Done. No agent is woken on the reader's behalf,
 *                so the body carries no `to_actor_id`.
 */
import { proposalOptions, stakesItems } from "./inboxThreadModel.js";

const text = (v) => String(v ?? "").trim();
const list = (v) => (Array.isArray(v) ? v : []);

export const HANDOFF_ACTION = "handoff_loop";

/** True when core applies the chosen option itself. */
export function isCoreAction(entry) {
  return text(entry?.execution_mode) === "core_action";
}

/** `{ action, why }` from `recommendation` (object or legacy string). */
export function recommendationOf(entry) {
  const rec = entry?.recommendation;
  const action = typeof rec === "string" ? text(rec) : text(rec?.action);
  const why =
    (typeof rec === "object" && rec ? text(rec.why) : "") ||
    text(entry?.recommendation_why);
  return { action, why };
}

/** alternatives[] as `{ action, consequence }`, labels only. */
export function alternativesOf(entry) {
  return list(entry?.alternatives)
    .map((a) =>
      typeof a === "string"
        ? { action: text(a), consequence: "" }
        : {
            action: text(a?.action || a?.label || a?.title),
            consequence: text(a?.consequence || a?.detail),
          },
    )
    .filter((a) => a.action);
}

/** Typed `options[]`, or Desk's options sent under `alternatives`. */
function typedOptions(entry) {
  const typed = list(entry?.options);
  if (typed.length) return typed;
  const alts = list(entry?.alternatives);
  return alts.some((a) => a && (a.id || a.value)) ? alts : [];
}

/**
 * The options to choose from, in core's order. Typed options win;
 * a legacy entry falls back to its `proposals` labels.
 *
 * @returns {{ index: number, id: string, value: string, label: string,
 *   action: string, outcome: string, recommended: boolean, detail: string,
 *   why: string, consequence: string, reversibility: string }[]}
 */
export function decisionOptions(entry) {
  const rec = recommendationOf(entry);
  const consequences = new Map(
    alternativesOf(entry).map((a) => [a.action, a.consequence]),
  );
  const typed = typedOptions(entry);
  // A checklist is answered per item. A recommendation is not a shortcut
  // past it, so only options the agent typed stand beside it.
  if (!typed.length && list(entry?.items).length) return [];
  const out = typed.length
    ? typed.map((o, index) => ({
        index,
        id: text(o?.id),
        value: text(o?.value),
        label: text(o?.label),
        action: text(o?.action),
        outcome: text(o?.outcome),
        recommended: Boolean(o?.recommended),
        detail: text(o?.description),
        why: text(o?.why),
        consequence: text(o?.consequence) || consequences.get(text(o?.label)),
        reversibility: text(o?.reversibility),
      }))
    : proposalOptions(entry).map((o, index) => ({
        index,
        id: "",
        value: "",
        label: o.label,
        action: "",
        outcome: "answered",
        recommended: o.recommended,
        detail: o.detail,
        why: "",
        consequence: consequences.get(o.label) ?? "",
        reversibility: "",
      }));
  const names = (o) => [o.id, o.value, o.label].includes(rec.action);
  if (rec.action && !out.some((o) => o.recommended)) {
    const hit = out.find(names);
    if (hit) hit.recommended = true;
  }
  for (const o of out) {
    o.consequence = text(o.consequence);
    if (o.consequence === o.detail) o.consequence = "";
    // The option replaces the recommendation callout, so it also carries a
    // recommendation that says more than the option's own name.
    if (o.recommended && !o.why)
      o.why = [names(o) ? "" : rec.action, rec.why].filter(Boolean).join(" — ");
  }
  return out.filter((o) => o.label).slice(0, 9);
}

/** True when a structured answer, not composer text, closes the ask. */
export function hasChoices(entry) {
  return list(entry?.items).length > 0 || decisionOptions(entry).length > 0;
}

/** The index of the option a decision entry chose, or -1. */
export function chosenOptionIndex(options, decision) {
  const id = text(decision?.option_id);
  const chosen = text(decision?.chosen_text);
  const byId = id ? options.findIndex((o) => o.id === id) : -1;
  if (byId >= 0) return byId;
  const byLabel = options.findIndex((o) => o.label === chosen);
  return byLabel >= 0 || !chosen
    ? byLabel
    : options.findIndex((o) => o.value === chosen);
}

/** "Reversible" / "Irreversible" pill for an option, or null. */
export function reversibilityPill(option) {
  const raw = text(option?.reversibility).replace(/_/g, " ");
  if (!raw) return null;
  return {
    text: raw[0].toUpperCase() + raw.slice(1),
    tone: /^(irreversible|not reversible)/i.test(raw) ? "danger" : "",
  };
}

/** Labeled facts an ask carries: `{ label, value }`. */
export function evidenceFacts(entry) {
  return list(entry?.evidence)
    .map((e) => ({ label: text(e?.label), value: text(e?.value) }))
    .filter((e) => e.value)
    .slice(0, 12);
}

/** What the ask's writer left unstructured, in words. */
export function lintNotes(entry) {
  return list(entry?.lint_warnings).map(
    (w) => text(w?.message) || text(w?.code).replace(/_/g, " "),
  );
}

/**
 * When an unanswered ask expires, or that it has. An expired ask was never
 * approved; core only reports that its time ran out.
 * @returns {{ at: string, expired: boolean } | null}
 */
export function expiryOf(entry, thread = null, now = Date.now()) {
  const at = text(entry?.expires_at || thread?.expires_at);
  const t = Date.parse(at);
  const expired = Boolean(entry?.expired || thread?.expired) || t <= now;
  return expired || Number.isFinite(t) ? { at, expired } : null;
}

export const CLAMP_CHARS = 480;
export const CLAMP_LINES = 6;

/** Whether opening prose is long enough to push the options out of view. */
export function isLongProse(prose) {
  const source = text(prose);
  return (
    source.length > CLAMP_CHARS || source.split(/\n+/).length > CLAMP_LINES
  );
}

/** Alternatives that are not already an option, to show as other paths. */
export function otherPaths(entry, options = decisionOptions(entry)) {
  const labels = new Set(options.map((o) => o.label.toLowerCase()));
  return alternativesOf(entry).filter(
    (a) => !labels.has(a.action.toLowerCase()),
  );
}

/**
 * The ask's context, in reading order. Empty strings are left out by the
 * caller. `decideBy` is the ISO instant (core sends `expires_at` for access).
 */
export function askContext(entry) {
  return {
    situation: text(entry?.situation),
    details: text(entry?.details),
    impact: text(entry?.impact),
    ifNoAnswer: text(entry?.if_no_answer),
    stakes: stakesItems(entry?.stakes),
    decideBy: text(entry?.decide_by),
    recommendation: recommendationOf(entry),
  };
}

const REF_KINDS = {
  card: { label: "Card", icon: "layers" },
  doc: { label: "Doc", icon: "doc" },
  document: { label: "Doc", icon: "doc" },
  event: { label: "Event", icon: "clock" },
  ruling: { label: "Ruling", icon: "book" },
};

/** The kind of a typed ref (`card:x` -> "card"), or "" for anything else. */
export function refKind(ref) {
  const kind = text(ref).split(":")[0].toLowerCase();
  return REF_KINDS[kind] && text(ref).includes(":") ? kind : "";
}

/** Blocked work as `{ ref, title }` and how many more the reader can't see. */
export function blockList(entry) {
  const items = list(entry?.blocks)
    .map((b) =>
      typeof b === "string"
        ? { ref: text(b), title: "" }
        : { ref: text(b?.ref), title: text(b?.title) },
    )
    .filter((b) => b.ref);
  const count = Math.max(Number(entry?.blocks_count) || 0, items.length);
  return { items, more: count - items.length };
}

/**
 * Typed workspace refs to show as chips (cards, docs, events, rulings),
 * deduplicated, leaving out refs already drawn as blocks or loop facts.
 * `titles` names refs whose title the page already knows.
 *
 * @returns {{ ref: string, kind: string, label: string, title: string, icon: string }[]}
 */
export function refChips(entry, { skip = [], titles = new Map() } = {}) {
  const seen = new Set(skip.map(text));
  const out = [];
  const add = (ref, label = "") => {
    const r = text(ref);
    const kind = refKind(r);
    if (!kind || seen.has(r)) return;
    seen.add(r);
    const title = text(titles.get(r)) || (label !== r ? text(label) : "");
    out.push({
      ref: r,
      kind,
      label: REF_KINDS[kind].label,
      title: title || r.slice(r.indexOf(":") + 1),
      icon: REF_KINDS[kind].icon,
    });
  };
  for (const l of list(entry?.links)) if (l && l.ref) add(l.ref, l.label);
  for (const r of list(entry?.refs)) add(r);
  return out;
}

/** External review links as `{ label, href }`; only http(s) gets an href. */
export function reviewLinks(entry) {
  return list(entry?.review_links)
    .map((l) => {
      if (typeof l === "string")
        return { label: l, href: /^https?:\/\//i.test(l) ? l : "" };
      const href = text(l?.url);
      return {
        label: text(l?.label || l?.title || href),
        href: /^https?:\/\//i.test(href) ? href : "",
      };
    })
    .filter((l) => l.label);
}

function person(raw) {
  const id = text(raw?.actor_id || raw?.id);
  if (!id) return null;
  return {
    id,
    name: text(raw?.display) || id.replace(/^actor:/, ""),
    host: text(raw?.host_display || raw?.host),
  };
}

/** "every 1h · effect budget 7d" from a loop cadence object. */
export function cadenceLabel(cadence, span = defaultSpan) {
  if (!cadence || typeof cadence !== "object") return text(cadence);
  const parts = [];
  const every = Number(cadence.every_seconds);
  const budget = Number(cadence.progress_budget_seconds);
  if (every > 0) parts.push(`every ${span(every)}`);
  if (budget > 0) parts.push(`effect budget ${span(budget)}`);
  return parts.join(" · ");
}

function defaultSpan(seconds) {
  const s = Math.round(seconds);
  if (s % 86_400 === 0) return `${s / 86_400}d`;
  if (s % 3_600 === 0) return `${s / 3_600}h`;
  if (s % 60 === 0) return `${s / 60}m`;
  return `${s}s`;
}

/**
 * Watcher loop facts, one per listed loop.
 * @returns {{ ref: string, title: string, cadence: string, stopRule: string,
 *   lastRunAt: string, lastRunAge: string,
 *   assignee: { id: string, name: string, host: string } | null,
 *   lastRunner: { id: string, name: string, host: string } | null }[]}
 */
export function loopFacts(entry) {
  return list(entry?.loop_facts)
    .map((f) => ({
      ref: text(f?.card_ref),
      title: text(f?.title) || text(f?.card_ref),
      cadence: cadenceLabel(f?.cadence),
      stopRule: text(f?.stop_rule) || text(f?.cadence?.stop_rule),
      lastRunAt: text(f?.last_run_at),
      lastRunAge: text(f?.last_run_age),
      assignee: person(f?.assignee),
      lastRunner: person(f?.last_runner),
    }))
    .filter((f) => f.ref || f.title);
}

/** Why a proposal was withdrawn, when core says. */
export function withdrawnReason(entry) {
  return text(entry?.status) === "withdrawn" ? text(entry?.meta?.reason) : "";
}

/**
 * The decide request for one option.
 * @param {any} entry the proposal entry
 * @param {ReturnType<typeof decisionOptions>[number]} option
 * @param {{ note?: string, toActorId?: string, handoffActorId?: string, requestKey: string, proposalRevision?: number }} input
 */
export function decideBody(entry, option, input) {
  const body = {
    inbox_item_id: text(entry?.inbox_item_id),
    proposal_index: option.index,
    response_text: option.label,
    outcome: option.outcome || "answered",
    note: text(input.note),
    request_key: input.requestKey,
  };
  if (option.id) body.option_id = option.id;
  // The reader's words travel apart from the chosen option. `note` stays for
  // servers that predate `comment`.
  if (body.note) body.comment = body.note;
  const revision = Number(entry?.proposal_revision ?? input.proposalRevision);
  if (revision > 0) body.proposal_revision = revision;
  if (option.action) body.action = option.action;
  if (option.action === HANDOFF_ACTION)
    body.handoff_actor_id = text(input.handoffActorId).replace(/^actor:/, "");
  if (!isCoreAction(entry)) {
    body.to_actor_id = text(input.toActorId);
    body.notify_mode = "original";
  }
  return body;
}

const DONE_COPY = {
  approve_access: "Access approved. Moved to Done.",
  deny_access: "Request denied. Moved to Done.",
  retire_loop: "Loop retired. Moved to Done.",
  snooze_loop: "Health alerts snoozed for 7 days. Moved to Done.",
};

/** Hold and confirmation copy for a Core-executed option. */
export function coreActionCopy(option, handoffName = "") {
  const label = text(option?.label) || "this option";
  const done =
    option?.action === HANDOFF_ACTION
      ? `Handed off${handoffName ? ` to ${handoffName}` : ""}. Moved to Done.`
      : (DONE_COPY[option?.action] ?? `“${label}” applied. Moved to Done.`);
  return { holding: `Applying “${label}”…`, done };
}

/**
 * The thread's initiative/subject crumb, even without `detail.context`:
 * the context, then the thread's subject ref and item, then a proposal's
 * subject ref or first loop card. `{ ref, title }`, or null.
 */
export function subjectCrumb(row, detail) {
  const ctx = detail?.context;
  const thread = detail?.thread ?? {};
  const proposals = list(detail?.entries).filter((e) => e?.kind === "proposal");
  const fact = proposals.flatMap((p) => list(p.loop_facts))[0];
  const ref =
    text(ctx?.ref) ||
    text(row?.subject_ref) ||
    text(thread.subject_ref) ||
    text(row?.subject_item?.ref) ||
    text(proposals.find((p) => text(p.subject_ref))?.subject_ref) ||
    text(fact?.card_ref);
  if (!ref) return null;
  const item = row?.subject_item ?? thread.subject_item;
  const known = [ctx?.title, item?.title, fact?.title]
    .map(text)
    .find((t) => t && t !== ref);
  return { ref, title: known || ref.replace(/^[a-z]+:/i, "") };
}
