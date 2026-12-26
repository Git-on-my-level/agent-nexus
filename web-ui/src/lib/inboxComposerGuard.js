import {
  compactHost,
  compactHostLabels,
  parseAgentIdentity,
} from "$lib/agentIdentity.js";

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
 * Pure apart from a small in-memory record of the last acknowledged owner
 * per thread (`rememberOwner`/`recallOwner`), so reopening a thread whose
 * owner changed while it was closed still guards a waiting draft. The record
 * belongs to one Inbox store (one reader) and one store epoch: a principal
 * switch gets a new store, a cleared reader bumps the epoch, and sign-out
 * calls `forgetOwners`, so it never outlives the reader who made it.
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
/** store -> Map(rowKey -> { epoch, owner, recipient }) */
let memory = new WeakMap();

function bucket(store, create = false) {
  if (!store || typeof store !== "object") return null;
  let map = memory.get(store);
  if (!map && create) {
    map = new Map();
    memory.set(store, map);
  }
  return map ?? null;
}

/**
 * Remember the owner the composer acknowledged for a thread in `store`, and
 * who the reply was going to then.
 */
export function rememberOwner(store, rowKey, ownerId, recipient = null) {
  const key = text(rowKey);
  const map = key ? bucket(store, true) : null;
  if (!map) return;
  map.delete(key);
  map.set(key, {
    epoch: store.epoch ?? 0,
    owner: text(ownerId),
    recipient: recipient ?? null,
  });
  while (map.size > MEMORY_LIMIT) map.delete(map.keys().next().value);
}

/**
 * What `store` last acknowledged for a thread in its current epoch, or the
 * fallbacks.
 * @returns {{ owner: string, recipient: any }}
 */
export function recallOwner(
  store,
  rowKey,
  fallbackOwner = "",
  fallbackRecipient = null,
) {
  const saved = bucket(store)?.get(text(rowKey));
  return saved && saved.epoch === (store.epoch ?? 0)
    ? { owner: saved.owner, recipient: saved.recipient ?? fallbackRecipient }
    : { owner: text(fallbackOwner), recipient: fallbackRecipient };
}

/** Forget remembered owners (all stores, or one store when given). */
export function forgetOwners(store = null) {
  if (store && typeof store === "object") {
    memory.delete(store);
    return;
  }
  memory = new WeakMap();
}

/** Copy for the reroute guard banner. */
export function rerouteGuardCopy(from, to) {
  const old = parseAgentIdentity(from ?? {});
  const next = parseAgentIdentity(to ?? {});
  const clash = old.name === next.name && old.host !== next.host;
  // Compact host labels, grown apart so the two hosts never read the same.
  const hosts = compactHostLabels([from ?? {}, to ?? {}]);
  const label = (id) => {
    const host = hosts.get(id.host) || id.hostLabel;
    return clash && host ? `${id.name} (${host})` : id.name;
  };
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
  if (who.host)
    parts.push({
      kind: "host",
      text: compactHost(who.host, recipient?.host_display) || who.hostLabel,
    });
  const label = parts.map((p) => p.text).join(" · ");
  const ws = text(workspace);
  return {
    parts,
    label,
    title: `Sends to ${who.full || who.name}${ws ? ` in ${ws}` : ""}`,
  };
}
