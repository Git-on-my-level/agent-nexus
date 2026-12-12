/**
 * Who a thread reply goes to when its owner cannot take it.
 *
 * The composer's `To:` never targets System (core's own actor) or an owner
 * that is archived, revoked or silent for more than seven days. Instead it
 * picks, deterministically:
 *
 *   1. the active assignee, then the last runner, named on the subject card
 *      (watcher loop facts, then the initiative's owner);
 *   2. an online agent on the owner's (or the loop's) host;
 *   3. the workspace's default recipient, if active;
 *   4. the first online agent, else the first active agent.
 *
 * With no active agent at all there is no recipient and Send stays off.
 * Pure: no I/O, no DOM, so every rule here is unit-tested.
 */
import { parseAgentIdentity } from "./agentIdentity.js";
import { isReservedSystemActorId } from "./systemActor.js";

export const SILENT_AFTER_MS = 7 * 24 * 60 * 60 * 1000;

const text = (v) => String(v ?? "").trim();
const bare = (id) => text(id).replace(/^actor:/, "");

/** System, by kind or by its reserved ids (`system`, `actor:anx-core`, …). */
export function isSystemActor(actor) {
  if (!actor) return false;
  const kind = text(actor.actor_kind || actor.kind).toLowerCase();
  return kind === "system" || isReservedSystemActorId(actor.id);
}

/**
 * Archived, revoked, or offline with no signal for more than seven days.
 * A human or System is not an agent and is never "inactive" here.
 */
export function isInactiveAgent(actor, now = Date.now()) {
  if (!actor) return true;
  const lifecycle = text(actor.lifecycle).toLowerCase();
  if (lifecycle === "archived" || lifecycle === "revoked") return true;
  if (text(actor.wake_state) !== "offline") return false;
  const at = Date.parse(text(actor.last_signal_at));
  return !Number.isFinite(at) || now - at > SILENT_AFTER_MS;
}

function isHuman(actor) {
  return text(actor?.actor_kind || actor?.kind).toLowerCase() === "human";
}

/** An agent that can receive a reply now or on its next check-in. */
export function isActiveAgent(actor, now = Date.now()) {
  return (
    Boolean(actor && bare(actor.id)) &&
    !isSystemActor(actor) &&
    !isHuman(actor) &&
    !isInactiveAgent(actor, now)
  );
}

/** May the owner keep the `To:` pill? Humans keep it; System never does. */
function ownerUsable(owner, now) {
  if (!owner || !bare(owner.id)) return false;
  if (isSystemActor(owner)) return false;
  if (isHuman(owner)) return true;
  return !isInactiveAgent(owner, now);
}

const hostOf = (a) => text(a?.host).toLowerCase();
const hostLabelOf = (a) => text(a?.host_display).toLowerCase();

/**
 * Hints from the thread for steps 1 and 2: `{ cardActors: string[], hosts: string[] }`.
 * `entries` are the thread's timeline; `context` is the detail's initiative.
 */
export function fallbackHints(entries, context) {
  const cardActors = [];
  const hosts = [];
  const proposals = (entries ?? []).filter((e) => e?.kind === "proposal");
  for (const p of proposals.reverse()) {
    for (const f of p.loop_facts ?? []) {
      for (const who of [f?.assignee, f?.last_runner]) {
        if (who?.actor_id) cardActors.push(bare(who.actor_id));
        if (who?.host_display) hosts.push(text(who.host_display).toLowerCase());
      }
    }
  }
  const owner = context?.owner;
  const ownerId = typeof owner === "string" ? owner : owner?.id;
  if (bare(ownerId)) cardActors.push(bare(ownerId));
  return { cardActors, hosts };
}

/**
 * @param {{
 *   owner: any,
 *   override?: string | { id: string, pinned?: boolean },
 *   agents?: any[],
 *   defaultRecipientId?: string,
 *   hints?: { cardActors?: string[], hosts?: string[] },
 *   now?: number,
 * }} input
 * @returns {{ recipient: any, replaced: any, reason: "" | "system" | "inactive", notice: string, none: boolean }}
 */
/** A `toOverride` value that pins a full recipient descriptor. */
export function isPinnedOverride(value) {
  return Boolean(
    value && typeof value === "object" && value.pinned && bare(value.id),
  );
}

/** The actor id a `toOverride` value names (a plain id or a pinned descriptor). */
export function overrideId(value) {
  return value && typeof value === "object" ? text(value.id) : text(value);
}

/**
 * Pin `recipient` as an explicit destination: a frozen plain copy of the
 * fields resolution and display read, so a later roster page can never
 * swap it for someone else.
 */
export function pinnedOverride(recipient) {
  if (!recipient || !bare(recipient.id)) return "";
  const pick = (k) => (recipient[k] === undefined ? {} : { [k]: recipient[k] });
  return Object.freeze({
    ...[
      "id",
      "display",
      "handle",
      "host",
      "host_display",
      "actor_kind",
      "kind",
      "lifecycle",
      "wake_state",
      "wake_transport",
      "last_signal_at",
    ].reduce((acc, k) => ({ ...acc, ...pick(k) }), {}),
    pinned: true,
  });
}

export function resolveRecipient({
  owner,
  override = "",
  agents = [],
  defaultRecipientId = "",
  hints = {},
  now = Date.now(),
}) {
  const roster = agents ?? [];
  const byId = (id) => roster.find((a) => bare(a?.id) === bare(id)) ?? null;
  const keep = (recipient) => ({
    recipient,
    replaced: null,
    reason: /** @type {""} */ (""),
    notice: "",
    none: false,
  });

  // A pinned descriptor (the composer's reroute guard) is an explicit
  // destination: it resolves to that recipient even when the roster page
  // does not list it, and never falls through to the owner. If it can no
  // longer take replies, Send stays off until the reader picks someone.
  if (isPinnedOverride(override)) {
    const pinned = byId(override.id) ?? override;
    if (ownerUsable(pinned, now)) return keep(pinned);
    return {
      recipient: null,
      replaced: pinned,
      reason: "pinned",
      notice: `${parseAgentIdentity(pinned).name} can’t take replies now · choose who gets this`,
      none: true,
    };
  }
  if (bare(overrideId(override))) {
    const picked = byId(overrideId(override));
    if (picked) return keep(picked);
    if (owner && bare(owner.id) === bare(overrideId(override)))
      return keep(owner);
  }
  if (ownerUsable(owner, now)) return keep(byId(owner.id) ?? owner);

  const active = roster.filter((a) => isActiveAgent(a, now));
  const online = active.filter((a) => text(a.wake_state) === "online");
  const fromCard = (hints.cardActors ?? [])
    .map((id) => active.find((a) => bare(a.id) === bare(id)))
    .find(Boolean);
  const hosts = new Set(
    [hostOf(owner), hostLabelOf(owner), ...(hints.hosts ?? [])].filter(Boolean),
  );
  const sameHost = hosts.size
    ? online.find((a) => hosts.has(hostOf(a)) || hosts.has(hostLabelOf(a)))
    : null;
  const fallbackDefault = active.find(
    (a) => bare(a.id) === bare(defaultRecipientId),
  );
  const recipient =
    fromCard ?? sameHost ?? fallbackDefault ?? online[0] ?? active[0] ?? null;

  const hasOwner = Boolean(owner && bare(owner.id));
  /** @type {"" | "system" | "inactive" | "pinned"} */
  const reason = !hasOwner ? "" : isSystemActor(owner) ? "system" : "inactive";
  const name = recipient ? parseAgentIdentity(recipient).name : "";
  let notice = "No active agents available to receive replies";
  if (recipient && reason === "system")
    notice = `System doesn’t take replies · sending to ${name}`;
  else if (recipient && reason === "inactive")
    notice = `${parseAgentIdentity(owner).name} is inactive · sending to ${name}`;
  else if (recipient) notice = "";
  return {
    recipient,
    replaced: hasOwner ? owner : null,
    reason,
    notice,
    none: !recipient,
  };
}
