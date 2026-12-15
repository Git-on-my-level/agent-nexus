/**
 * Mutable view endpoints for the UI state matrix, layered over the shared
 * workspace mock (`installWorkspaceApi`): the brief, initiative detail,
 * document detail / history / search, and the agents roster. Each endpoint
 * honours `api.hold[name]` (in-flight) and `api.fail[name]` (error) like the
 * shared mock, so a driver flips a field and drives the next state.
 */

import brief from "../../../contracts/fixtures/brief/brief.v1.json" with { type: "json" };

import { installShellReads } from "./uiStateHarness.js";
import { installWorkspaceApi } from "./workspaceApiMock.js";

export const BRIEF = brief;

const ACTOR = "actor-operator";
const STAMP = "2026-12-01T10:00:00Z";

export function work(handle, title, extra = {}) {
  return {
    ref: `card:${handle}`,
    id: handle,
    handle,
    title,
    board_ref: "board:initiatives",
    phase: "in_progress",
    owner: "builder",
    source: { authority: "nexus", native_status: "Ready" },
    freshness: { status: "unknown" },
    definition_of_done: ["Shipped"],
    updated_at: STAMP,
    ...extra,
  };
}

export function documentRow(id, title, extra = {}) {
  return {
    id,
    handle: id,
    ref: `document:${id}`,
    title,
    summary: `${title} summary.`,
    state: "active",
    head_revision_id: `rev-${id}-2`,
    head_revision_number: 2,
    created_at: STAMP,
    created_by: ACTOR,
    updated_at: STAMP,
    updated_by: ACTOR,
    ...extra,
  };
}

function revisions(id, title) {
  const base = {
    document_id: id,
    content_type: "text",
    created_by: ACTOR,
  };
  return [
    {
      ...base,
      revision_id: `rev-${id}-1`,
      revision_number: 1,
      created_at: "2026-11-01T10:00:00Z",
      content: `# ${title}\n\nFirst draft body.`,
    },
    {
      ...base,
      revision_id: `rev-${id}-2`,
      revision_number: 2,
      created_at: STAMP,
      content: `# ${title}\n\nCurrent body for ${title}.`,
    },
  ];
}

export function rosterAgent(name, host, state, extra = {}) {
  return {
    id: `agent-${name}-${host}`,
    ref: `actor:actor-${name}-${host}`,
    actor_id: `actor-${name}-${host}`,
    host_id: `host-${host}`,
    host_slug: host,
    name,
    handle: `${name}.${host}`,
    display_name: `${name} on ${host}`,
    identity_kind: "derived",
    state,
    bridge_online: state === "working",
    current_card_ref: null,
    current_card_title: null,
    last_progress_note: null,
    last_progress_at: null,
    active_run: null,
    open_asks_count: 0,
    last_signal_at: new Date(Date.now() - 3 * 60_000).toISOString(),
    revoked_at: null,
    ...extra,
  };
}

/**
 * @param {import("@playwright/test").Page} page
 * @param {Record<string, unknown>} [overrides]
 */
export async function installViewApi(page, overrides = {}) {
  const api = await installWorkspaceApi(page, {
    brief: { ...brief, generated_at: new Date().toISOString() },
    docHistory: {},
    searchResults: null,
    roster: [],
    ...overrides,
  });
  await installShellReads(page);

  const json = (route, body, status = 200) =>
    route.fulfill({
      status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  /** Same hold / fail switches as the shared mock. */
  const respond = async (route, name, build) => {
    api.calls.push({ name });
    if (api.hold[name]) await api.hold[name].promise;
    const failure = api.fail[name];
    if (failure)
      return json(
        route,
        {
          error: {
            code: failure.code ?? "test_failure",
            message: failure.message ?? "Synthetic failure",
          },
        },
        failure.status ?? 500,
      );
    const body = build();
    return body === undefined
      ? json(route, { error: { code: "not_found", message: "not found" } }, 404)
      : json(route, body);
  };
  const api404 = (pathname) => api.allow404?.(pathname);
  const at = (pattern, handler) =>
    page.route(
      (url) => pattern.test(url.pathname),
      (route) => {
        const url = new URL(route.request().url());
        return handler(route, decodeURIComponent(url.pathname), url);
      },
    );

  await at(/^\/brief$/, (route) => respond(route, "brief", () => api.brief));

  await at(/^\/work$/, (route, _path, url) => {
    if (route.request().method() !== "GET") return route.fallback();
    return respond(route, "work", () => {
      const q = (url.searchParams.get("q") ?? "").toLowerCase();
      return {
        work: api.work.filter((w) => w.title.toLowerCase().includes(q)),
        next_cursor: "",
      };
    });
  });
  await at(/^\/cards\/[^/]+\/plan$/, (route) => json(route, { plan: null }));
  await at(/^\/work\/[^/]+\/participants$/, (route) =>
    json(route, { participants: [], next_cursor: "" }),
  );
  await at(/^\/work\/[^/]+(\/observations)?$/, (route, path) => {
    const [, ref, sub] = path.match(/^\/work\/([^/]+)(\/observations)?$/);
    if (ref === "capabilities")
      return json(route, { capabilities: api.capabilities });
    if (ref === "ungrouped") return json(route, { work: [], has_more: false });
    if (sub)
      return respond(route, "observations", () => ({
        observations: [],
        next_cursor: "",
      }));
    return respond(route, "getWork", () => {
      const found = api.work.find(
        (w) => w.ref === ref || w.handle === ref || `card:${w.handle}` === ref,
      );
      if (!found) api404(path);
      return found ? { work: found } : undefined;
    });
  });

  const matching = (url) => {
    const q = (url.searchParams.get("q") ?? "").toLowerCase();
    return api.documents.filter((d) =>
      `${d.title} ${d.summary}`.toLowerCase().includes(q),
    );
  };
  await at(/^\/docs\/search$/, (route, _path, url) =>
    respond(route, "searchDocuments", () => ({
      documents: matching(url),
      next_cursor: "",
    })),
  );
  await at(/^\/docs$/, (route, _path, url) =>
    route.request().method() === "GET"
      ? respond(route, "listDocuments", () => ({ documents: matching(url) }))
      : route.fallback(),
  );
  // Later routes win in Playwright: keep `/docs/search` out of the detail one.
  await at(/^\/docs\/(?!search$)[^/]+$/, (route, path) => {
    const id = path.split("/")[2];
    return respond(route, `getDocument:${id}`, () => {
      const document = api.documents.find((d) => d.id === id);
      if (!document) return undefined;
      return { document, revision: revisions(id, document.title)[1] };
    });
  });
  await at(/^\/docs\/[^/]+\/revisions$/, (route, path) => {
    const id = path.split("/")[2];
    const document = api.documents.find((d) => d.id === id);
    return respond(route, "getDocumentHistory", () => ({
      revisions: revisions(id, document?.title ?? id),
    }));
  });
  await at(/^\/docs\/[^/]+\/revisions\/[^/]+$/, (route, path) => {
    const [, , id, , revisionId] = path.split("/");
    const document = api.documents.find((d) => d.id === id);
    return respond(route, "getDocumentRevision", () => ({
      revision:
        revisions(id, document?.title ?? id).find(
          (r) => r.revision_id === revisionId,
        ) ?? null,
    }));
  });
  await at(/^\/threads\/[^/]+\/timeline$/, (route) =>
    json(route, {
      events: [],
      artifacts: {},
      topics: {},
      cards: {},
      documents: {},
      document_revisions: {},
    }),
  );

  await at(/^\/agents$/, (route) =>
    respond(route, "roster", () => ({ agents: api.roster })),
  );
  await at(/^\/agents\/[^/]+$/, (route, path) => {
    const key = path.split("/")[2];
    return respond(route, "agent", () => {
      const agent = api.roster.find((a) => a.handle === key || a.id === key);
      if (!agent) return undefined;
      return {
        agent,
        recent_cards: [],
        recent_runs: [],
        open_asks: [],
        recent_notes: [],
      };
    });
  });
  await at(/^\/hosts\/[^/]+$/, (route, path) =>
    json(route, {
      host: {
        id: path.split("/")[2],
        slug: path.split("/")[2].replace(/^host-/, ""),
        display_name: path.split("/")[2].replace(/^host-/, ""),
        discovered_adapters: [],
        excluded_names: [],
        agents: [],
        created_at: STAMP,
        revoked_at: null,
      },
    }),
  );
  await at(/^\/refs\/resolve$/, (route) =>
    json(route, {
      items: (route.request().postDataJSON()?.refs ?? []).map((ref) => ({
        ref,
        resolvable: false,
      })),
    }),
  );
  return api;
}
