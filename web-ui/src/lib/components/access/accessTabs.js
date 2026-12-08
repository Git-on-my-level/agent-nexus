/**
 * Access page tabs: People · Agents · Machines · Pending · Audit.
 *
 * Machines is the one home of host cards and bridge setup. Pending opens
 * first whenever something waits on a decision; otherwise People, except a
 * workspace with no machine yet opens on Machines, where the setup prompt
 * lives.
 */
export const ACCESS_TABS = ["people", "agents", "machines", "pending", "audit"];

/** Former ids and anchors that still land on the right tab. */
const ALIASES = {
  hosts: "machines",
  host: "machines",
  machine: "machines",
  requests: "pending",
  "host-requests": "pending",
  principals: "people",
  directory: "agents",
  log: "audit",
  events: "audit",
};

/** A `?tab=` value as a tab id, or "" when it names none. */
export function normalizeAccessTab(value) {
  const key = String(value ?? "")
    .trim()
    .toLowerCase();
  if (ACCESS_TABS.includes(key)) return key;
  return ALIASES[key] ?? "";
}

/** Which tab a `#fragment` link (CLI, agent pages, the tour) belongs to. */
export function accessTabForHash(hash) {
  const id = decodeURIComponent(String(hash ?? "").replace(/^#/, ""));
  if (!id) return "";
  if (id === "host-requests") return "pending";
  if (id === "hosts" || id.startsWith("host-")) return "machines";
  if (id === "agents") return "agents";
  if (id === "people") return "people";
  return normalizeAccessTab(id);
}

/**
 * The tab a fresh visit opens on, decided once when the reads land.
 * @param {{ pending: number, hosts: number, hostsReady: boolean }} state
 */
export function defaultAccessTab({ pending, hosts, hostsReady }) {
  if (pending > 0) return "pending";
  if (hostsReady && hosts === 0) return "machines";
  return "people";
}
