/**
 * Deterministic Initiatives seed for the UI state matrix: a handful of cards
 * across phases on two boards, plus Core-shaped answers for the card detail,
 * boards, moves and creates. Generic names only.
 *
 * Every endpoint goes through the shared mock's `api.hold` / `api.fail` /
 * `api.calls`, so a transition can hold or fail a read by name:
 *   work, getWork, observations, boards, moveCard, createWork.
 */

export const INITIATIVES_PATH = "/o/local/w/local/initiatives";
export const detailPath = (ref) =>
  `${INITIATIVES_PATH}/${encodeURIComponent(ref)}`;

const AT = "2026-12-07T15:00:00.000Z";
const stamp = (hours = 0) =>
  new Date(Date.parse(AT) - hours * 3_600_000).toISOString();

function card(handle, extra = {}) {
  return {
    ref: `card:${handle}`,
    id: handle,
    handle,
    title: `Initiative ${handle}`,
    board_ref: "board:platform",
    source: { authority: "nexus" },
    phase: "backlog",
    owner: "actor-operator",
    next_actor: "actor-operator",
    next_action: "Review the latest evidence",
    freshness: { status: "unknown" },
    version: 1,
    thread_id: `${handle}-thread`,
    updated_at: stamp(1),
    ...extra,
  };
}

export function initiativesSeed() {
  return [
    card("calibration", {
      title: "Ship the calibration fix",
      summary: "Rig 4 drifted overnight; the fix is ready behind a flag.",
      phase: "in_progress",
      priority: "P1",
      definition_of_done: ["Rig 4 passes the overnight sweep"],
      next_actor: "actor:codex",
      next_action: "Run the overnight sweep on build-node-01",
      relations: [{ kind: "blocks", ref: "card:sweep" }],
    }),
    card("sweep", {
      title: "Nightly sweep hardening",
      phase: "review",
      definition_of_done: ["Sweep reports land by 06:00"],
    }),
    card("docs", {
      title: "Document the release checklist",
      phase: "ready",
      board_ref: "board:docs",
    }),
    card("blocked", {
      title: "Unblock the packed-host updater on alex-notebook-pro",
      phase: "blocked",
      priority: "critical",
      blockers: ["Waiting on the updater signing key"],
    }),
    card("done", { title: "Retire the legacy route", phase: "done" }),
  ];
}

export const BOARDS = [
  { ref: "board:platform", title: "Platform", updated_at: stamp(1) },
  { ref: "board:docs", title: "Docs", updated_at: stamp(1) },
];

/**
 * @param {import("@playwright/test").Page} page
 * @param {Function} installWorkspaceApi the shared mock installer
 * @param {{ work?: any[] }} [options]
 */
export async function installInitiativesApi(
  page,
  installWorkspaceApi,
  options = {},
) {
  const api = await installWorkspaceApi(page, {
    work: options.work ?? initiativesSeed(),
    agents: [
      {
        id: "agent-codex",
        actor_id: "actor:codex",
        name: "codex",
        handle: "codex.build-node-01",
        host_slug: "build-node-01",
        display_name: "codex on build-node-01",
        state: "working",
      },
    ],
  });
  api.boards = BOARDS.map((b) => ({ ...b }));

  const json = (route, body, status = 200) =>
    route.fulfill({
      status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });

  /** Hold / fail / record, like the shared mock's `respond`. */
  const respond = async (route, name, build, status = 200) => {
    const path = new URL(route.request().url()).pathname;
    api.calls.push({ name, path, method: route.request().method() });
    if (api.hold[name]) await api.hold[name].promise;
    const failure = api.fail[name];
    if (failure) {
      return json(
        route,
        {
          error: {
            code: failure.code ?? "test_failure",
            message: failure.message ?? String(failure),
          },
        },
        failure.status ?? 500,
      );
    }
    return json(route, typeof build === "function" ? build() : build, status);
  };

  // Registered after the shared mock, so it sees requests first and falls
  // back to it for everything it does not own.
  await page.route("**/*", async (route) => {
    const request = route.request();
    if (!["fetch", "xhr"].includes(request.resourceType()))
      return route.fallback();
    const url = new URL(request.url());
    const path = decodeURIComponent(url.pathname);
    const method = request.method();
    if (path.startsWith("/o/") || path.includes("__data.json"))
      return route.fallback();

    if (path === "/refs/resolve" && method === "POST") {
      const { refs = [] } = request.postDataJSON() ?? {};
      return json(route, {
        items: refs.map((ref) => {
          const work = api.work.find((w) => w.ref === ref);
          return work
            ? {
                ref,
                resolvable: true,
                kind: "card",
                title: work.title,
                phase: work.phase,
              }
            : { ref, resolvable: false };
        }),
      });
    }
    if (path === "/brief" && method === "GET")
      return respond(route, "brief", () => ({
        schema: "brief.v1",
        generated_at: AT,
        principal: { id: "actor-operator", display: "Operator", kind: "human" },
        decisions: [],
        initiatives: [],
        loops: [],
      }));
    if (path === "/boards" && method === "GET")
      return respond(route, "boards", () => ({ boards: api.boards }));
    if (path.startsWith("/boards/") && method === "GET")
      return respond(route, "board", () => ({
        board:
          api.boards.find((b) => b.ref === path.slice("/boards/".length)) ??
          api.boards[0],
      }));
    const move = path.match(/^\/cards\/(.+)\/move$/);
    if (move && method === "POST")
      return respond(route, "moveCard", () => {
        const body = request.postDataJSON() ?? {};
        const work = api.work.find((w) => w.ref === move[1]);
        work.phase = body.column_key;
        work.version += 1;
        const board =
          api.boards.find((b) => b.ref === work.board_ref) ?? api.boards[0];
        board.updated_at = new Date(
          Date.parse(board.updated_at) + 1000,
        ).toISOString();
        return { card: { ...work }, board };
      });
    if (path === "/work" && method === "GET")
      return respond(route, "work", () => {
        const q = (url.searchParams.get("q") || "").toLowerCase();
        const phase = url.searchParams.get("phase");
        return {
          work: api.work.filter(
            (w) =>
              (!q || w.title.toLowerCase().includes(q)) &&
              (!phase || w.phase === phase),
          ),
          next_cursor: "",
        };
      });
    if (path === "/work" && method === "POST")
      return respond(
        route,
        "createWork",
        () => {
          const body = request.postDataJSON() ?? {};
          const work = { ...body, ref: "card:created", handle: "created" };
          return { work };
        },
        201,
      );
    const sub = path.match(/^\/work\/(.+?)\/(observations|participants)$/);
    if (sub && method === "GET")
      return respond(route, sub[2], () =>
        sub[2] === "observations"
          ? { observations: [], next_cursor: "" }
          : { participants: [], next_cursor: "" },
      );
    if (/^\/(work|cards)\/.+\/plan$/.test(path) && method === "GET")
      return json(route, { plan: { steps: [] }, plan_state: null });
    const one = path.match(/^\/work\/([^/]+)$/);
    if (one && method === "GET" && one[1] !== "capabilities") {
      if (
        !api.work.some((w) => w.ref === one[1]) &&
        !api.fail[`getWork:${one[1]}`]
      )
        api.fail[`getWork:${one[1]}`] = { status: 404, code: "not_found" };
      return respond(route, `getWork:${one[1]}`, () => {
        const work = api.work.find((w) => w.ref === one[1]);
        return { work };
      });
    }
    return route.fallback();
  });
  return api;
}
