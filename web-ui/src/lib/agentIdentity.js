/**
 * One identity model for agents everywhere in the UI.
 *
 * Agents usually carry a display name like `claude on build-node-01` *and*
 * a separate host, so a surface that prints both prints the host twice.
 * `parseAgentIdentity` splits the display once: `name` is what a row shows,
 * `host` stays available as a quiet tag, and `full` keeps the long form for
 * tooltips, accessible names and legacy @mention matching.
 *
 * Pure: no I/O, no DOM. Visual truncation is CSS, never JS, so search and
 * copy still see the whole value.
 */

import { hashSeed } from "./avatarModel.js";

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

/**
 * Generic device words only: a host's kind is a guess from its own name, so
 * no user or fleet names belong in these lists.
 */
const LAPTOP_WORDS = new Set([
  "macbook",
  "mbp",
  "mba",
  "air",
  "laptop",
  "notebook",
  "book",
  "thinkpad",
  "xps",
  "surface",
  "framework",
]);
const DESKTOP_WORDS = new Set([
  "studio",
  "mini",
  "imac",
  "desktop",
  "tower",
  "workstation",
  "pc",
  "nuc",
]);

/** @typedef {"laptop" | "desktop" | "server"} HostKind */

/**
 * What kind of machine a host looks like, for its glyph. Anything that is
 * not plainly a laptop or desktop (VMs, CI runners, control boxes, unknown)
 * reads as a server.
 *
 * @param {unknown} host
 * @param {unknown} [display]
 * @returns {HostKind}
 */
export function hostKind(host, display = "") {
  const tokens = (text(display) || text(host))
    .toLowerCase()
    .split(/[-_.\s]+/)
    .filter(Boolean);
  if (tokens.some((t) => LAPTOP_WORDS.has(t))) return "laptop";
  if (tokens.some((t) => DESKTOP_WORDS.has(t))) return "desktop";
  return "server";
}

/**
 * A stable 1..8 tint for a host, so one machine keeps one colour on every
 * surface (`--host-N`).
 *
 * @param {unknown} host
 */
export function hostHue(host) {
  return (hashSeed(String(host || "").toLowerCase()) % 8) + 1;
}

/** Longest compact label before it is cut to its trailing tokens. */
export const COMPACT_HOST_MAX = 14;

/** A host's own alias, when it says something the slug does not. */
function aliasOf(host, display) {
  const alias = text(display);
  const lower = alias.toLowerCase();
  if (!alias || lower === text(host).toLowerCase()) return "";
  return lower === shortHost(host).toLowerCase() ? "" : alias;
}

/**
 * The trailing `-` tokens of a short host: at least two when it has two,
 * growing leftwards while it fits, plus `extra` more to break a tie.
 */
function tailLabel(short, extra = 0) {
  if (short.length <= COMPACT_HOST_MAX) return short;
  const tokens = short.split("-");
  if (tokens.length < 2) return short;
  let n = 2;
  while (
    n < tokens.length &&
    tokens.slice(-(n + 1)).join("-").length <= COMPACT_HOST_MAX
  )
    n++;
  return tokens.slice(-Math.min(tokens.length, n + extra)).join("-");
}

/**
 * A host label that fits a dense row: the alias when one is set, else the
 * short host whole when it fits, else its distinctive tail
 * (`alex-notebook-pro` → `notebook-pro`). The full slug belongs in the
 * tooltip. Use `compactHostLabels` when several hosts share a surface.
 *
 * @param {unknown} host
 * @param {unknown} [display]
 */
export function compactHost(host, display = "") {
  return aliasOf(host, display) || tailLabel(shortHost(host));
}

/** `{ host, display }` for a host string, host record, picker row or agent. */
function hostEntry(item) {
  if (typeof item === "string") return { host: text(item), display: "" };
  if (item?.agent) return hostEntry(item.agent);
  if (item && "slug" in item)
    return { host: text(item.slug), display: text(item.display_name) };
  return {
    host: parseAgentIdentity(item ?? {}).host,
    display: text(item?.host_display),
  };
}

/**
 * Compact labels for every host in `items` (host slugs, host records, picker
 * rows or agents), keyed by slug. Two hosts that would read the same grow
 * leftwards one token at a time until they differ or use the whole slug;
 * hosts sharing an alias get their slug label appended (`Build box (node-a)`).
 *
 * @param {Iterable<any>} items
 * @returns {Map<string, string>}
 */
export function compactHostLabels(items) {
  /** @type {Map<string, { display: string, extra: number }>} */
  const entries = new Map();
  for (const item of items ?? []) {
    const { host, display } = hostEntry(item);
    if (host && !entries.has(host)) entries.set(host, { display, extra: 0 });
  }
  const label = (slug, e) =>
    aliasOf(slug, e.display) || tailLabel(shortHost(slug), e.extra);
  const out = new Map();
  for (let pass = 0; pass < 16; pass++) {
    const byLabel = new Map();
    for (const [slug, e] of entries) {
      const l = label(slug, e);
      out.set(slug, l);
      const k = l.toLowerCase();
      byLabel.set(k, [...(byLabel.get(k) ?? []), slug]);
    }
    let grew = false;
    for (const slugs of byLabel.values()) {
      if (slugs.length < 2) continue;
      for (const slug of slugs) {
        const e = entries.get(slug);
        if (aliasOf(slug, e.display)) continue;
        const before = label(slug, e);
        e.extra++;
        if (label(slug, e) !== before) grew = true;
        else e.extra--;
      }
    }
    if (!grew) break;
  }
  // Aliases never grow, so two hosts sharing one (both "Build box") would
  // still read the same: suffix each aliased one with its own slug label.
  const byLabel = new Map();
  for (const [slug, l] of out) {
    const k = l.toLowerCase();
    byLabel.set(k, [...(byLabel.get(k) ?? []), slug]);
  }
  for (const slugs of byLabel.values()) {
    const aliased = slugs.filter((slug) =>
      aliasOf(slug, entries.get(slug).display),
    );
    if (slugs.length < 2 || !aliased.length) continue;
    const plain = compactHostLabels(slugs);
    for (const slug of aliased)
      out.set(slug, `${out.get(slug)} (${plain.get(slug)})`);
  }
  return out;
}

function isAgentLike(agent) {
  const kind = text(agent?.kind || agent?.actor_kind).toLowerCase();
  if (kind === "human" || kind === "system") return false;
  return text(agent?.id) !== "system";
}

/**
 * @param {any} agent an inbox recipient, roster summary or actor payload
 * @returns {{ id: string, name: string, host: string, hostLabel: string, hostKind: HostKind, hostHue: number, full: string, handle: string }}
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
    hostKind: hostKind(host, agent?.host_display),
    hostHue: hostHue(host),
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
