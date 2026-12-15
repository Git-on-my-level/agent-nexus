/**
 * Deterministic Docs seed for the UI state matrix: a list (active, archived,
 * threaded and plain docs), per-document heads and history, a discussion
 * timeline with an anchored comment, and the search / lifecycle / revision
 * resolver routes. Handlers read `api` at request time, so a transition flips
 * `api.hold.<name>` (in-flight) or `api.fail.<name>` (error) and drives the UI.
 */

export const DOCS_PATH = "/o/local/w/local/docs";

const ACTOR_ID = "actor-operator";
const AT = "2026-12-07T15:00:00Z";

const PLAIN_BODY =
  "# Meeting notes\n\nAgreed to rotate the build-node-01 keys.";
const THREADED_BODY = [
  "# Launch readiness",
  "",
  "Check the callback copy before the beta switch flips.",
  "",
  "## Rollback",
  "",
  "| Step | Owner | Window |",
  "| --- | --- | --- |",
  "| Freeze writes | platform-oncall | 5m |",
  "| Drain queue | release-oncall | 12m |",
  "",
  "## Support handoff",
  "",
  "Keep this wording exact for the support handoff.",
].join("\n");

function doc(overrides) {
  const id = String(overrides.id);
  return {
    handle: id,
    ref: `document:${id}`,
    state: "active",
    head_revision_id: `rev-${id}-3`,
    head_revision_number: 3,
    updated_at: AT,
    updated_by: ACTOR_ID,
    created_at: "2026-12-01T10:00:00Z",
    created_by: ACTOR_ID,
    tags: [],
    ...overrides,
  };
}

function revision(id, content, overrides = {}) {
  return {
    revision_id: `rev-${id}-3`,
    document_id: id,
    revision_number: 3,
    content_type: "text",
    content_hash: `sha256-${id}`,
    revision_hash: `revhash-${id}-3`,
    created_at: AT,
    created_by: ACTOR_ID,
    content,
    ...overrides,
  };
}

const DOCS = {
  "doc-plain-notes": doc({
    id: "doc-plain-notes",
    title: "Meeting notes",
    summary: "Weekly sync on workspace-alpha.",
  }),
  "doc-launch": doc({
    id: "doc-launch",
    title: "Launch readiness",
    summary: "What has to be true before the beta switch flips.",
    tags: ["knowledge", "launch"],
    thread_id: "thread-launch",
    comment_count: 2,
  }),
  "doc-runbook": doc({
    id: "doc-runbook",
    title: "Release runbook",
    summary: "How a release is cut on build-node-01.",
    state: "archived",
    archived_at: "2026-12-05T10:00:00Z",
    archived_by: ACTOR_ID,
  }),
};

const REVISIONS = {
  "doc-plain-notes": revision("doc-plain-notes", PLAIN_BODY),
  "doc-launch": revision("doc-launch", THREADED_BODY),
  "doc-runbook": revision(
    "doc-runbook",
    "# Release runbook\n\nCut, tag, ship.",
  ),
};

/** Older revisions first; the page reverses them. */
export function historyFor(id) {
  const head = REVISIONS[id] ?? revision(id, "");
  return [
    {
      ...head,
      revision_id: `rev-${id}-1`,
      revision_number: 1,
      revision_hash: `revhash-${id}-1`,
      created_at: "2026-12-01T10:00:00Z",
      content: "# First cut\n\nThe very first draft.",
    },
    {
      ...head,
      revision_id: `rev-${id}-2`,
      revision_number: 2,
      revision_hash: `revhash-${id}-2`,
      created_at: "2026-12-04T10:00:00Z",
      content: "# Second cut\n\nStill rough.",
    },
    head,
  ];
}

const TIMELINE = [
  {
    id: "evt-launch-1",
    ts: "2026-12-07T13:00:00Z",
    type: "message_posted",
    actor_id: ACTOR_ID,
    thread_id: "thread-launch",
    refs: ["thread:thread-launch", "document:doc-launch"],
    summary: "Message: the readiness wording is close.",
    payload: { text: "The readiness wording is close." },
  },
  {
    id: "evt-launch-2",
    ts: "2026-12-07T14:00:00Z",
    type: "message_posted",
    actor_id: ACTOR_ID,
    thread_id: "thread-launch",
    refs: ["thread:thread-launch", "document:doc-launch"],
    summary: "Message: keep support handoff visible.",
    payload: { text: "Keep support handoff visible in the intro." },
  },
];

/**
 * @param {import("@playwright/test").Page} page
 * @param {(page: any, overrides?: any) => Promise<any>} installWorkspaceApi
 */
export async function installDocsApi(page, installWorkspaceApi) {
  const api = await installWorkspaceApi(page, {
    actors: [{ id: ACTOR_ID, display_name: "Operator", tags: ["human"] }],
  });
  Object.assign(api, {
    docList: Object.values(DOCS).map((d) => ({ ...d })),
    detail: Object.fromEntries(
      Object.entries(DOCS).map(([k, v]) => [k, { ...v }]),
    ),
    revisions: { ...REVISIONS },
    searchResults: null,
    docTimeline: TIMELINE,
  });

  const json = (route, status, body) =>
    route.fulfill({
      status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });

  async function respond(route, name, build) {
    api.calls.push({ name, method: route.request().method() });
    if (api.hold[name]) await api.hold[name].promise;
    const failure = api.fail[name];
    if (failure) {
      const message = failure.message ?? String(failure);
      return json(route, failure.status ?? 500, {
        error: { code: "test_failure", message, details: message },
      });
    }
    return json(route, 200, typeof build === "function" ? build() : build);
  }

  /**
   * Page routes (`/o/…/docs/…`) and Vite module URLs share these path shapes,
   * so match the core API pathname anchored, never as a substring. Routes
   * registered later win, so these override the shared mock.
   */
  const apiRoute = (pattern, handler) =>
    page.route(
      (url) => pattern.test(url.pathname),
      (route) => handler(route, new URL(route.request().url()).pathname),
    );
  const docId = (pathname) =>
    decodeURIComponent(pathname.split("/docs/")[1].split("/")[0]);

  await apiRoute(/^\/docs$/, (route) => {
    if (route.request().method() === "POST") {
      return respond(route, "createDocument", () => {
        const body = route.request().postDataJSON() ?? {};
        const created = doc({
          id: "doc-created",
          title: body?.document?.title ?? "Created",
        });
        api.detail[created.id] = created;
        api.revisions[created.id] = revision(created.id, body?.content ?? "");
        api.docList = [created, ...api.docList];
        return { document: created, revision: api.revisions[created.id] };
      });
    }
    return respond(route, "listDocuments", () => ({ documents: api.docList }));
  });

  await apiRoute(/^\/docs\/[^/]+$/, (route, pathname) => {
    const id = docId(pathname);
    if (route.request().method() === "PATCH") {
      return respond(route, "patchDocument", () => {
        const patch = route.request().postDataJSON()?.patch ?? {};
        api.detail[id] = { ...api.detail[id], ...patch };
        return { document: api.detail[id], revision: api.revisions[id] };
      });
    }
    return respond(route, `getDocument:${id}`, () =>
      api.detail[id]
        ? { document: api.detail[id], revision: api.revisions[id] ?? null }
        : { document: null },
    );
  });

  await apiRoute(/^\/docs\/[^/]+\/revisions$/, (route, pathname) => {
    const id = docId(pathname);
    if (route.request().method() === "POST") {
      return respond(route, "updateDocument", () => {
        const body = route.request().postDataJSON() ?? {};
        const next = revision(id, body.content ?? "", {
          revision_id: `rev-${id}-4`,
          revision_number: 4,
          created_at: "2026-12-08T10:00:00Z",
        });
        api.revisions[id] = next;
        api.detail[id] = {
          ...api.detail[id],
          head_revision_id: next.revision_id,
          head_revision_number: 4,
        };
        return { document: api.detail[id], revision: next };
      });
    }
    return respond(route, "getDocumentHistory", () => ({
      revisions: historyFor(id),
    }));
  });

  await apiRoute(/^\/docs\/[^/]+\/revisions\/[^/]+$/, (route, pathname) => {
    const id = docId(pathname);
    const revisionId = decodeURIComponent(pathname.split("/revisions/")[1]);
    return respond(route, `getDocumentRevision:${revisionId}`, () => ({
      revision:
        historyFor(id).find((r) => r.revision_id === revisionId) ?? null,
    }));
  });

  await apiRoute(
    /^\/docs\/[^/]+\/(archive|unarchive|trash|restore)$/,
    (route, pathname) => {
      const id = docId(pathname);
      const action = pathname.split("/").at(-1);
      return respond(route, `${action}Document`, () => {
        const state =
          action === "archive"
            ? "archived"
            : action === "trash"
              ? "trashed"
              : "active";
        api.detail[id] = {
          ...api.detail[id],
          state,
          archived_at: state === "archived" ? AT : "",
          trashed_at: state === "trashed" ? AT : "",
        };
        api.docList = api.docList.map((row) =>
          row.id === id ? { ...row, state } : row,
        );
        return { document: api.detail[id], revision: api.revisions[id] };
      });
    },
  );

  // Registered after `/docs/{id}` so the more specific route wins.
  await apiRoute(/^\/docs\/search$/, (route) =>
    respond(route, "searchDocuments", () => ({
      documents: api.searchResults ?? api.docList.slice(0, 2),
      next_cursor: "",
    })),
  );

  await apiRoute(/^\/refs\/resolve$/, (route) =>
    respond(route, "resolveRefs", () => {
      const refs = route.request().postDataJSON()?.refs ?? [];
      return {
        items: refs.map((ref) => {
          const value = String(ref).replace(/^document_revision:/, "");
          for (const id of Object.keys(api.detail)) {
            if (historyFor(id).some((r) => r.revision_id === value)) {
              return {
                ref,
                resolvable: true,
                kind: "document_revision",
                parent_ref: `document:${id}`,
                url: `/docs/${id}?revision=${value}`,
              };
            }
          }
          return { ref, resolvable: false };
        }),
      };
    }),
  );

  await apiRoute(/^\/threads\/[^/]+\/timeline$/, (route) =>
    respond(route, "threadTimeline", () => ({
      thread: { id: "thread-launch", title: "Launch readiness" },
      events: api.docTimeline,
      artifacts: {},
      topics: {},
      cards: {},
      documents: { "doc-launch": api.detail["doc-launch"] },
      document_revisions: { "rev-doc-launch-3": api.revisions["doc-launch"] },
    })),
  );

  return api;
}
