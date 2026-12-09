/**
 * One identity model for agents everywhere in the UI.
 *
 * Agents usually carry a display name like `claude on omi-control-01` *and*
 * a separate host, so a surface that prints both prints the host twice.
 * `parseAgentIdentity` splits the display once: `name` is what a row shows,
 * `host` stays available as a quiet tag, and `full` keeps the long form for
 * tooltips, accessible names and legacy @mention matching.
 *
 * Pure: no I/O, no DOM. Visual truncation is CSS, never JS, so search and
 * copy still see the whole value.
 */

/** @param {unknown} v */
const text = (v) => String(v ?? "").trim();

const SPLIT_ON = /^(.+?) on ([a-z0-9][\w.-]*)$/i;

/**
 * Generic suffixes that never help tell two machines apart. No user- or
 * fleet-specific rules belong here; a host's own display name is the place
 * for a personal alias.
 */
const GENERIC_SUFFIXES = [
  /\.tail[\w-]*\.ts\.net$/i,
  /[.-](local|lan|home|internal)$/i,
];

/**
 * Short label for a host: its own display name when somebody set one that
 * differs from the slug, else the slug minus generic suffixes and any DNS
 * tail after the first dot.
 *
 * @param {unknown} host
 * @param {unknown} [hostDisplay]
 */
export function shortHost(host, hostDisplay = "") {
  const slug = text(host);
  const alias = text(hostDisplay);
  if (alias && alias.toLowerCase() !== slug.toLowerCase()) return alias;
  if (!slug) return "";
  let out = slug;
  for (const re of GENERIC_SUFFIXES) out = out.replace(re, "");
  const dot = out.indexOf(".");
  if (dot > 0) out = out.slice(0, dot);
  return out || slug;
}

function isAgentLike(agent) {
  const kind = text(agent?.kind || agent?.actor_kind).toLowerCase();
  if (kind === "human" || kind === "system") return false;
  return text(agent?.id) !== "system";
}

/**
 * @param {any} agent an inbox recipient, roster summary or actor payload
 * @returns {{ id: string, name: string, host: string, hostLabel: string, full: string, handle: string }}
 */
export function parseAgentIdentity(agent) {
  const id = text(agent?.id || agent?.actor_id);
  const bareId = id.replace(/^actor:/, "");
  let host = text(agent?.host || agent?.host_slug || agent?.target_host);
  const display = text(
    agent?.display || agent?.display_name || agent?.target_display,
  );
  const agentLike = isAgentLike(agent);
  let name = text(agent?.name);

  if (!name && display) {
    name = display;
    if (agentLike) {
      if (host) {
        const suffix = ` on ${host}`;
        if (
          display.length > suffix.length &&
          display.toLowerCase().endsWith(suffix.toLowerCase())
        )
          name = display.slice(0, -suffix.length).trim();
      } else {
        const m = display.match(SPLIT_ON);
        if (m) {
          name = m[1].trim();
          host = m[2];
        }
      }
    }
  }
  if (!name) name = text(agent?.handle || agent?.username) || bareId || "agent";

  const hostLabel = shortHost(host, agent?.host_display);
  const handle =
    text(agent?.handle) ||
    (host ? `${name}.${host}` : name).replace(/\s+/g, "-").toLowerCase();
  return {
    id,
    name,
    host,
    hostLabel,
    full: host ? `${name} on ${host}` : name,
    handle,
  };
}

/** The short name a visual surface shows for an agent. */
export function agentLabel(agent) {
  return parseAgentIdentity(agent).name;
}

/**
 * Names that appear on more than one host in `agents`, lower-cased. A row
 * whose name is in this set needs its host tag at full contrast.
 *
 * @param {any[]} agents
 */
export function ambiguousNames(agents) {
  const seen = new Map();
  for (const a of agents ?? []) {
    const { name, host } = parseAgentIdentity(a);
    const key = name.toLowerCase();
    const hosts = seen.get(key) ?? new Set();
    hosts.add(host);
    seen.set(key, hosts);
  }
  return new Set([...seen].filter(([, h]) => h.size > 1).map(([n]) => n));
}

/**
 * Token inserted for an @mention: the bare name when it is unique in the
 * roster, else `name.host` so the server can tell which one was meant.
 *
 * @param {any} agent
 * @param {any[]} agents
 */
export function mentionHandle(agent, agents) {
  const { name, host } = parseAgentIdentity(agent);
  const token = name.replace(/\s+/g, "-");
  if (!host || !ambiguousNames(agents).has(name.toLowerCase())) return token;
  return `${token}.${host}`;
}

/**
 * A raw machine id rather than a name: `agent_7402d7a4-6f7b-…`, a bare UUID,
 * or a long hex handle. A visual surface never leads with one of these.
 */
const RAW_ID =
  /^(?:actor:)?(?:(?:agent|actor)[_-])?(?:[0-9a-f]{8}-[0-9a-f]{4}-|[0-9a-f]{16,}$)/i;

/** @param {unknown} value */
export function isRawAgentId(value) {
  return RAW_ID.test(text(value));
}

/**
 * The short, human name a row shows for an owner label: the agent's name
 * without its host (`claude on dev-laptop` → `claude`), or `fallback` when all
 * there is is a raw id. The full label belongs in the element's title.
 *
 * @param {unknown} label
 * @param {{ fallback?: string }} [options]
 */
export function readableOwnerName(label, { fallback = "Agent" } = {}) {
  const raw = text(label);
  if (!raw) return "";
  if (isRawAgentId(raw)) return fallback;
  const { name } = parseAgentIdentity({ display: raw });
  return isRawAgentId(name) ? fallback : name;
}
