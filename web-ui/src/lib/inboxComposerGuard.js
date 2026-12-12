import { parseAgentIdentity } from "$lib/agentIdentity.js";

/**
 * Who a reply goes to must never change behind the reader's back.
 *
 * `ownerChangeDecision` reads one owner change on the open thread:
 * - "none":  the owner is the one the composer already acknowledged;
 * - "ack":   accept it silently (no draft, the reader rerouted it here,
 *            an explicit `To:` choice already pins the recipient, or the
 *            reply was already going to the new owner);
 * - "guard": someone else moved the thread while a draft is in the box.
 *            The composer pins `To:` to the previous recipient, keeps the
 *            draft untouched, and asks: keep the old one, or switch.
 *
 * `destinationSummary` is the compact "workspace · actor · host" label pinned
 * beside Send, so the destination is in view while typing.
 *
 * Pure apart from a small per-tab memory of the last acknowledged owner per
 * thread (`rememberOwner`/`recallOwner`), so reopening a thread whose owner
 * changed while it was closed still guards a waiting draft.
 */

const text = (v) => String(v ?? "").trim();

/**
 * @param {{
 *   ackedOwnerId?: string,
 *   ownerId?: string,
 *   draft?: string,
 *   overrideId?: string,
 *   userInitiated?: boolean,
 *   previousRecipientId?: string,
 * }} input
 * @returns {"none" | "ack" | "guard"}
 */
export function ownerChangeDecision({
  ackedOwnerId = "",
  ownerId = "",
  draft = "",
  overrideId = "",
  userInitiated = false,
  previousRecipientId = "",
} = {}) {
  const was = text(ackedOwnerId);
  const next = text(ownerId);
  if (was === next) return "none";
  if (!was) return "ack";
  if (userInitiated) return "ack";
  if (!text(draft)) return "ack";
  if (text(overrideId)) return "ack";
  const prev = text(previousRecipientId);
  if (!prev || prev === next) return "ack";
  return "guard";
}

const MEMORY_LIMIT = 200;
const memory = new Map();

/**
 * Remember the owner the composer acknowledged for a thread, and who the
 * reply was going to then.
 */
export function rememberOwner(rowKey, ownerId, recipient = null) {
  const key = text(rowKey);
  if (!key) return;
  memory.delete(key);
  memory.set(key, { owner: text(ownerId), recipient: recipient ?? null });
  while (memory.size > MEMORY_LIMIT) memory.delete(memory.keys().next().value);
}

/**
 * What this tab last acknowledged for a thread, or the fallbacks.
 * @returns {{ owner: string, recipient: any }}
 */
export function recallOwner(
  rowKey,
  fallbackOwner = "",
  fallbackRecipient = null,
) {
  const saved = memory.get(text(rowKey));
  return saved
    ? { owner: saved.owner, recipient: saved.recipient ?? fallbackRecipient }
    : { owner: text(fallbackOwner), recipient: fallbackRecipient };
}

/** Forget every remembered owner (sign-out, principal switch, tests). */
export function forgetOwners() {
  memory.clear();
}

/** Copy for the reroute guard banner. */
export function rerouteGuardCopy(from, to) {
  const old = parseAgentIdentity(from ?? {});
  const next = parseAgentIdentity(to ?? {});
  const clash = old.name === next.name && old.hostLabel !== next.hostLabel;
  const label = (id) =>
    clash && id.hostLabel ? `${id.name} (${id.hostLabel})` : id.name;
  return {
    text: `Thread owner changed to ${label(next)}. Your draft still goes to ${label(old)}.`,
    keep: `Keep ${label(old)}`,
    switchTo: `Switch to ${label(next)}`,
  };
}

/**
 * The destination pinned beside Send.
 * @param {any} recipient the agent a reply goes to
 * @param {{ workspace?: string }} [opts] workspace label, only when several are shown
 * @returns {{ parts: { kind: "workspace" | "actor" | "host", text: string }[], label: string, title: string }}
 */
export function destinationSummary(recipient, { workspace = "" } = {}) {
  if (!recipient) return { parts: [], label: "", title: "" };
  const who = parseAgentIdentity(recipient);
  const parts = [];
  if (text(workspace)) parts.push({ kind: "workspace", text: text(workspace) });
  if (who.name) parts.push({ kind: "actor", text: who.name });
  if (who.hostLabel) parts.push({ kind: "host", text: who.hostLabel });
  const label = parts.map((p) => p.text).join(" · ");
  const where = [
    who.hostLabel ? `on ${who.hostLabel}` : "",
    text(workspace) ? `in ${text(workspace)}` : "",
  ]
    .filter(Boolean)
    .join(" ");
  return {
    parts,
    label,
    title: `Sends to ${who.full || who.name}${where ? ` ${where}` : ""}`,
  };
}
