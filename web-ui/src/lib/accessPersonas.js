import { KNOWN_ADAPTERS } from "$lib/agentPresence.js";
import { formatAgo } from "$lib/time/format.js";

/**
 * Persona activity for the Access page.
 *
 * Agents mint personas freely, so a host's roster fills with one-off names.
 * "Active" is per persona: its own last authenticated use (`last_used_at`),
 * its own presence or an open run, within seven days. The host bridge
 * heartbeat never makes a persona active.
 */

const ACTIVE_WINDOW_MS = 7 * 24 * 60 * 60 * 1000;

function text(value) {
  return String(value ?? "").trim();
}

function time(value) {
  const parsed = Date.parse(text(value));
  return Number.isFinite(parsed) ? parsed : Number.NaN;
}

/** adapter, adopted, or persona. */
export function personaKind(agent, host) {
  const name = text(agent?.name);
  if (
    KNOWN_ADAPTERS.has(name) ||
    (host?.discovered_adapters ?? []).includes(name)
  ) {
    return "adapter";
  }
  return text(agent?.identity_kind) === "adopted" ? "adopted" : "persona";
}

/** The persona's own most recent use, as epoch ms, or NaN. */
export function personaLastUsed(agent) {
  const times = [agent?.last_used_at, agent?.last_progress_at]
    .map(time)
    .filter(Number.isFinite);
  return times.length ? Math.max(...times) : Number.NaN;
}

export function isPersonaActive(agent, now = Date.now()) {
  if (!agent || agent.revoked_at || agent.archived_at) return false;
  const state = text(agent.state);
  if (state === "working" || state === "waiting_on_human" || agent.active_run) {
    return true;
  }
  const used = personaLastUsed(agent);
  return Number.isFinite(used) && now - used <= ACTIVE_WINDOW_MS;
}

/** Row subline: when this persona was last used, in its own terms. */
export function personaUseLabel(agent, now = Date.now()) {
  if (agent?.archived_at) {
    const age = formatAgo(agent.archived_at, now);
    const how =
      text(agent.archived_reason) === "inactive" ? "auto-archived" : "archived";
    return age ? `${how} ${age}` : how;
  }
  const used = personaLastUsed(agent);
  if (!Number.isFinite(used)) return "never used";
  return `used ${formatAgo(used, now) || "just now"}`;
}
