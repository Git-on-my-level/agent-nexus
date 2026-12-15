/**
 * Deterministic Agents seed for the UI state matrix. Two agents share the
 * name "claude" on different machines so the roster has to disambiguate
 * them; the rest cover every derived state the roster groups by.
 */

export const AGENTS_PATH = "/o/local/w/local/agents";

const NOW = Date.UTC(2026, 11, 7, 15, 0, 0);
const ago = (minutes) => new Date(NOW - minutes * 60_000).toISOString();

const HOSTS = {
  notebook: {
    id: "host_notebook",
    slug: "alex-notebook-pro",
    display_name: "alex-notebook-pro",
  },
  build: {
    id: "host_build",
    slug: "build-node-01",
    display_name: "build-node-01",
  },
};

function agent(name, host, state, overrides = {}) {
  return {
    id: `agent-${name}-${host.slug}`,
    ref: `actor:actor-${name}-${host.slug}`,
    actor_id: `actor-${name}-${host.slug}`,
    host_id: host.id,
    host_slug: host.slug,
    name,
    handle: `${name}.${host.slug}`,
    display_name: `${name} on ${host.slug}`,
    identity_kind: "derived",
    state,
    bridge_online: state === "working",
    current_card_ref: null,
    current_card_title: null,
    last_progress_note: null,
    last_progress_at: null,
    active_run: null,
    open_asks_count: 0,
    last_signal_at: ago(3),
    revoked_at: null,
    ...overrides,
  };
}

const WAITING_ASK = {
  id: "evt-ask",
  inbox_item_id: "inbox:ask:thread-1:evt-ask:evt-ask",
  title: "Confirm the release window",
  severity: "high",
  created_at: ago(90),
  kind: "ask",
  subject_ref: "card:release-window",
  subject_title: "Release window",
  requester_actor_id: "actor-claude-alex-notebook-pro",
};

export const ROSTER = [
  agent("claude", HOSTS.notebook, "waiting_on_human", {
    open_asks_count: 1,
    waiting_ask: WAITING_ASK,
  }),
  agent("claude", HOSTS.build, "working", {
    current_card_ref: "card:tune-sweep",
    current_card_title: "Tune the nightly sweep",
    last_progress_note: "Sweep window narrowed to 20 minutes",
    last_progress_at: ago(6),
    active_run: {
      run_id: "run-1",
      adapter: "claude",
      model: "default",
      duration_seconds: 840,
    },
  }),
  agent("codex", HOSTS.build, "idle", { last_signal_at: ago(120) }),
  agent("packager", HOSTS.notebook, "stale", { last_signal_at: ago(60 * 60) }),
];

function host(h) {
  return {
    ...h,
    ref: `host:${h.id}`,
    handle: h.slug,
    os_user: "operator",
    hostname: `${h.slug}.local`,
    discovered_adapters: ["claude", "codex"],
    key_id: `hkey_${h.id}`,
    excluded_names: [],
    agents: [],
    created_at: ago(60 * 24 * 3),
    revoked_at: null,
  };
}

const json = (route, status, body) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

const isApiCall = (route) =>
  ["fetch", "xhr"].includes(route.request().resourceType()) &&
  !route.request().url().includes("__data.json");

/**
 * The shared workspace mock plus the roster, agent detail and host routes.
 * `api.roster`, `api.fail.roster`, `api.fail.detail` and `api.hold.roster` /
 * `api.hold.detail` drive the states.
 *
 * @param {import("@playwright/test").Page} page
 */
export async function installAgentsApi(page, installWorkspaceApi) {
  const api = await installWorkspaceApi(page, {
    hosts: Object.values(HOSTS).map(host),
  });
  api.roster = ROSTER.map((a) => ({ ...a }));
  const mock = (pattern, handler) =>
    page.route(pattern, (route) =>
      isApiCall(route) ? handler(route) : route.fallback(),
    );

  await mock(/\/agents(\?.*)?$/, async (route) => {
    api.calls.push({ name: "roster" });
    if (api.hold.roster) await api.hold.roster.promise;
    if (api.fail.roster)
      return json(route, 500, {
        error: { code: "internal", message: api.fail.roster },
      });
    return json(route, 200, { agents: api.roster });
  });
  await mock(/\/agents\/[^/?]+(\?.*)?$/, async (route) => {
    const url = new URL(route.request().url());
    const key = decodeURIComponent(url.pathname.split("/agents/")[1]);
    api.calls.push({ name: `detail:${key}` });
    if (api.hold.detail) await api.hold.detail.promise;
    if (api.fail.detail)
      return json(route, 500, {
        error: { code: "internal", message: api.fail.detail },
      });
    const found = api.roster.find((a) => a.handle === key || a.id === key);
    if (!found)
      return json(route, 404, {
        error: { code: "not_found", message: "agent not found" },
      });
    return json(route, 200, {
      agent: found,
      recent_cards: [],
      recent_runs: [],
      open_asks: found.waiting_ask ? [found.waiting_ask] : [],
      recent_notes: [],
    });
  });
  await mock(/\/refs\/resolve$/, (route) => json(route, 200, { items: [] }));
  await mock(/\/events\?.*actor_id=/, (route) =>
    json(route, 200, { events: [] }),
  );
  await mock(/(?<!\/auth)\/hosts\/(?!bridge-status)[^/?]+$/, (route) => {
    const id = new URL(route.request().url()).pathname.split("/").pop();
    const h = Object.values(HOSTS).find((x) => x.id === id);
    return h
      ? json(route, 200, { host: host(h) })
      : json(route, 404, { error: { code: "not_found" } });
  });
  return api;
}
