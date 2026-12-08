/**
 * Mutable browser-side mock of the workspace API for layout-audit specs.
 *
 * Every endpoint reads its behavior from the returned `api` object at request
 * time, so a test flips a field and drives the UI into the next state:
 *   - `api.hold.<name>`: a deferred the response waits on (in-flight states)
 *   - `api.fail.<name>`: respond with an error body instead of the payload
 *
 * Only the endpoints the PM / threads / settings surfaces call are served;
 * anything else on the core origin answers 404 JSON so a page never blocks on
 * a real backend.
 */

import { expect } from "@playwright/test";

import { EXPECTED_SCHEMA_VERSION } from "../../src/lib/config.js";
import { getExpectedCommandRegistryDigest } from "../../src/lib/commandRegistryDigest.js";
import { holdOpenStream } from "./openStream.js";
import { normalizeBasePath } from "../../src/lib/pathUtils.js";

/**
 * Text painted outside the viewport that the reader cannot get to.
 *
 * Exported separately from the assertion so the rule itself can be tested: it
 * is a geometry heuristic with real teeth, and a hole in it silently passes
 * the very layouts it exists to catch.
 *
 * @param {import("@playwright/test").Page} page
 * @returns {Promise<string[]>} one line per offender, at most six
 */
export async function findClippedContent(page) {
  return page.evaluate(() => {
    const out = [];
    /** Does this box tell the reader there is more text than it shows? */
    const truncates = (style) =>
      (style.textOverflow === "ellipsis" ||
        style.getPropertyValue("-webkit-line-clamp") !== "none") &&
      style.overflowX !== "visible";

    /**
     * Can the reader get to this text?
     *
     * Walk out from the element, carrying the rect that still has to be
     * reachable. A box that scrolls, or that ellipsizes, takes honest
     * responsibility for the overflow inside it — but only while that box is
     * itself visible, so the walk continues with the box's own rect rather
     * than stopping there. A box that cuts the rect and does neither has eaten
     * the text, and nothing further out can give it back: scrolling the plan
     * brings a node into view, it does not reveal what the node's own
     * `overflow: hidden` cut off.
     *
     * Both halves of that have been wrong here before. Stopping at the first
     * non-visible ancestor called a working scroller a clip. Accepting an
     * ellipsis and returning passed an 800px ellipsis box inside a 300px
     * `overflow: hidden` parent, where neither the text nor the ellipsis is on
     * screen.
     */
    const reachable = (el) => {
      let target = el.getBoundingClientRect();
      let absorbed = false;

      for (let node = el.parentElement; node; node = node.parentElement) {
        const style = getComputedStyle(node);
        if (style.overflowX === "visible") continue;
        const box = node.getBoundingClientRect();
        const scrolls =
          /(auto|scroll)/.test(style.overflowX) &&
          node.scrollWidth > node.clientWidth + 1;
        const ellipsizes = truncates(style);
        const cuts = target.right > box.right + 1 || target.left < box.left - 1;
        if (cuts && !scrolls && !ellipsizes) return false;
        if (scrolls || ellipsizes) {
          absorbed = true;
          target = box;
        }
      }
      // Nothing took responsibility, so the text simply hangs off the page;
      // and whatever did has to be on screen itself to be any use.
      return absorbed && target.right <= innerWidth + 1 && target.left >= -1;
    };

    for (const el of document.body.querySelectorAll("*")) {
      const own = Array.from(el.childNodes)
        .filter((node) => node.nodeType === 3)
        .map((node) => node.nodeValue)
        .join("")
        .trim();
      if (!own) continue;
      const rect = el.getBoundingClientRect();
      if (rect.width < 3 || rect.height < 3) continue;
      if (rect.right <= innerWidth + 1 && rect.left >= -1) continue;
      if (rect.bottom <= 0 || rect.top >= innerHeight) continue;
      const style = getComputedStyle(el);
      if (style.visibility !== "visible" || style.position === "fixed")
        continue;
      if (parseFloat(style.opacity || "1") < 0.1) continue;
      if (reachable(el)) continue;
      out.push(
        `<${el.tagName.toLowerCase()}.${String(el.className).split(/\s+/).slice(0, 3).join(".")}> "${own.slice(0, 40)}" right=${Math.round(rect.right)} vw=${innerWidth}`,
      );
      if (out.length >= 6) break;
    }
    return out;
  });
}

/**
 * The workspace shell clips its main column (`overflow: hidden`), so content
 * wider than the viewport is cut off silently instead of making the document
 * scroll: the layout audit's `page-overflow-x` check cannot see it. This
 * asserts that no text is painted outside the viewport with no way to reach it.
 *
 * @param {import("@playwright/test").Page} page
 * @param {string} label
 */
export async function expectNoClippedContent(page, label) {
  const offenders = await findClippedContent(page);
  expect
    .soft(
      offenders,
      `Content is clipped outside the viewport in state "${label}":\n  ${offenders.join("\n  ")}`,
    )
    .toEqual([]);
}

export function deferred() {
  let resolve;
  const promise = new Promise((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

const SELF = {
  agent_id: "human-operator",
  actor_id: "actor-operator",
  username: "operator@example.com",
  principal_kind: "human",
  auth_method: "passkey",
};

/**
 * @param {import("@playwright/test").Page} page
 * @param {Record<string, unknown>} [overrides] seed fields merged into `api`
 */
export async function installWorkspaceApi(
  page,
  overrides = {},
  { basePath = "" } = {},
) {
  const prefix = normalizeBasePath(basePath);
  const digest = await getExpectedCommandRegistryDigest();
  const api = {
    self: SELF,
    authenticated: true,
    actors: [
      { id: "actor-operator", display_name: "Operator", tags: ["human"] },
    ],
    principals: [],
    work: [],
    workCursor: "",
    capabilities: { refresh_executor_configured: true },
    secrets: [],
    revealValue: "example-secret-value-0000",
    threads: [],
    // Threaded Inbox: InboxThreadSummary rows; details by thread id.
    inboxThreads: [],
    inboxDetails: {},
    inboxAgents: [],
    events: [],
    eventsPageInfo: { has_more: false, next_cursor: "" },
    timeline: [],
    topic: null,
    documents: [],
    artifacts: [],
    hold: {},
    fail: {},
    calls: [],
    ...overrides,
  };

  await page.addInitScript(() => {
    localStorage.setItem("workspaceTourSeen.local", "1");
    localStorage.setItem("workspaceTourSeen.local:local", "1");
  });
  await page.context().addCookies([
    {
      name: "anx_ui_session_local",
      value: "test-refresh-token",
      domain: "127.0.0.1",
      path: "/",
      httpOnly: true,
    },
  ]);

  await page.route("**/*", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const pathname = decodeURIComponent(url.pathname);
    const path =
      prefix && pathname.startsWith(`${prefix}/`)
        ? pathname.slice(prefix.length)
        : pathname;
    const method = request.method();

    if (
      request.isNavigationRequest() ||
      path.startsWith("/o/") ||
      path.startsWith("/hosted/") ||
      path.startsWith("/@") ||
      path.startsWith("/src/") ||
      path.startsWith("/node_modules/") ||
      path.startsWith("/.svelte-kit/") ||
      path.startsWith("/_app/") ||
      path.includes("__data.json") ||
      /\.(js|css|svg|png|json|ico|woff2?)$/.test(path)
    ) {
      return route.continue();
    }

    const reply = (body, status = 200) =>
      route.fulfill({
        status,
        contentType: "application/json",
        body: JSON.stringify(body),
      });

    /** Gate + error hook shared by every business endpoint. */
    const respond = async (name, build, status = 200) => {
      api.calls.push({ name, path, method });
      if (api.hold[name]) await api.hold[name].promise;
      const failure = api.fail[name];
      if (failure) {
        return reply(
          failure.body ?? {
            error: {
              code: failure.code ?? "test_failure",
              message: failure.message ?? String(failure),
              details: failure.details ?? failure.message ?? String(failure),
            },
          },
          failure.status ?? 500,
        );
      }
      const body = typeof build === "function" ? build() : build;
      return reply(body, status);
    };

    if (path === "/meta/handshake" || path === "/version") {
      return reply({
        schema_version: EXPECTED_SCHEMA_VERSION,
        command_registry_digest: digest,
        api_version: "v1",
        core_version: "synthetic-ui-test",
        dev_actor_mode: api.devActorMode === true,
        human_auth_mode: "workspace_local",
      });
    }
    if (path === "/auth/session") {
      return reply(
        api.authenticated
          ? { authenticated: true, agent: api.self }
          : { authenticated: false },
      );
    }
    if (path === "/auth/bootstrap/status")
      return reply({ bootstrap_required: false });
    if (path === "/actors") return reply({ actors: api.actors });
    if (path === "/auth/principals")
      return reply({ principals: api.principals, next_cursor: "" });
    if (path === "/auth/invites") return reply({ invites: [] });
    if (path === "/auth/audit") return reply({ events: [], next_cursor: "" });
    if (path === "/home/unread")
      return reply({
        groups: [],
        unread_count: 0,
        group_count: 0,
        generated_at: new Date().toISOString(),
      });
    if (path === "/home/read") return reply({ ok: true });
    if (path === "/inbox") return reply({ items: [], total: 0 });
    if (path === "/inbox/threads" && method === "GET")
      return respond("inboxThreads", () => {
        const mailbox = url.searchParams.get("mailbox") || "inbox";
        const counts = { inbox: 0, waiting: 0, snoozed: 0, done: 0 };
        for (const t of api.inboxThreads) counts[t.mailbox] += 1;
        return {
          threads: api.inboxThreads.filter((t) => t.mailbox === mailbox),
          counts: { ...counts, waiting_active: 0 },
          default_recipient_actor_id: "",
          agents: api.inboxAgents,
          next_cursor: "",
        };
      });
    if (/^\/inbox\/threads\/[^/]+$/.test(path) && method === "GET") {
      const id = path.split("/").pop();
      const thread = api.inboxThreads.find((t) => t.thread_id === id);
      if (!thread) return reply({ error: { code: "not_found" } }, 404);
      return respond(`inboxThread:${id}`, () => ({
        thread,
        participants: [],
        summary_text: "",
        child_threads: [],
        entries: [],
        context: null,
        agents: api.inboxAgents,
        ...api.inboxDetails[id],
      }));
    }
    if (/^\/inbox\/threads\/[^/]+\/read$/.test(path))
      return reply({ thread_id: path.split("/")[3], unread: false });
    const threadWrite = path.match(
      /^\/inbox\/threads\/([^/]+)(?:\/(reply|decide|resolve|reopen|snooze|fork))?$/,
    );
    if (threadWrite && method === "POST") {
      const id = decodeURIComponent(threadWrite[1]);
      const action = threadWrite[2] || "compose";
      return respond(`inbox:${action}`, () => {
        const body = request.postDataJSON() ?? {};
        if (!threadWrite[2]) return { error: { code: "not_found" } };
        const current = api.inboxThreads.find((t) => t.thread_id === id);
        if (!current) return { error: { code: "not_found" } };
        const patch =
          action === "resolve"
            ? { mailbox: "done", turn: "none" }
            : action === "reopen"
              ? { mailbox: "inbox", turn: "needs_human" }
              : action === "snooze"
                ? {
                    mailbox: body.until ? "snoozed" : "inbox",
                    snoozed_until: body.until ?? "",
                  }
                : action === "reply" || action === "decide"
                  ? { mailbox: "waiting", turn: "waiting_on_agent" }
                  : {};
        Object.assign(current, patch);
        if (action === "fork") {
          const child = {
            ...current,
            thread_id: body.thread_id || `fork-${api.inboxThreads.length + 1}`,
            subject: body.subject || "Split thread",
            mailbox: "waiting",
            spawned_from: { thread_id: id, subject: current.subject },
          };
          api.inboxThreads.push(child);
          api.inboxDetails[child.thread_id] = {
            entries: [
              {
                id: `${child.thread_id}-m`,
                kind: "message",
                body: body.body || "",
                actor: {
                  id: "actor-operator",
                  display: "Operator",
                  kind: "human",
                },
                created_at: new Date().toISOString(),
              },
            ],
          };
          return {
            thread: child,
            entries: api.inboxDetails[child.thread_id].entries,
          };
        }
        const detail = {
          thread: current,
          entries: api.inboxDetails[id]?.entries ?? [],
          agents: api.inboxAgents,
        };
        api.inboxDetails[id] = { ...api.inboxDetails[id], ...detail };
        return detail;
      });
    }
    if (path === "/inbox/threads" && method === "POST")
      return respond(
        "inbox:compose",
        () => {
          const body = request.postDataJSON() ?? {};
          const thread = {
            thread_id: `composed-${api.inboxThreads.length + 1}`,
            ref: "thread:composed",
            subject: body.subject || "New thread",
            mailbox: "waiting",
            turn: "waiting_on_agent",
            unread: false,
            owner_agent:
              (api.inboxAgents ?? []).find((a) => a.id === body.to_actor_id) ??
              api.inboxAgents?.[0] ??
              null,
            last_activity_at: new Date().toISOString(),
          };
          api.inboxThreads.push(thread);
          const entries = [
            {
              id: `${thread.thread_id}-m`,
              kind: "message",
              body: body.body || "",
              actor: {
                id: "actor-operator",
                display: "Operator",
                kind: "human",
              },
              created_at: thread.last_activity_at,
            },
          ];
          api.inboxDetails[thread.thread_id] = { entries };
          return { thread, entries, agents: api.inboxAgents };
        },
        201,
      );
    if (path === "/inbox/settings")
      return reply({ default_recipient_actor_id: null, updated_at: "" });
    if (path === "/agents") return reply({ agents: api.agents ?? [] });
    if (path === "/hosts") return reply({ hosts: api.hosts ?? [] });
    if (path === "/hosts/bridge-status" && method === "POST")
      return reply({
        as_of: new Date().toISOString(),
        hosts: (api.hosts ?? []).map((h) => ({
          host_id: h.id,
          revoked_at: h.revoked_at ?? null,
          bridge: null,
          agents: [],
          agents_truncated: false,
        })),
      });
    if (path === "/boards") return reply({ boards: [] });
    if (path === "/topics") return reply({ topics: [] });
    if (path.startsWith("/stream/")) return holdOpenStream(page, route);

    // ---- Work / integrations -----------------------------------------------
    if (path === "/work/capabilities")
      return respond("capabilities", () => ({
        capabilities: api.capabilities,
      }));
    if (path === "/work" && method === "GET")
      return respond("work", () => ({
        work: api.work,
        next_cursor: url.searchParams.get("cursor") ? "" : api.workCursor,
      }));

    // ---- Secrets -----------------------------------------------------------
    if (path === "/secrets" && method === "GET")
      return respond("secrets", () => ({ secrets: api.secrets }));
    if (path === "/secrets" && method === "POST")
      return respond(
        "createSecret",
        () => {
          const body = request.postDataJSON() ?? {};
          const secret = {
            id: `secret-${api.secrets.length + 1}`,
            name: body.name,
            description: body.description ?? "",
            updated_at: new Date().toISOString(),
          };
          api.secrets = [...api.secrets, secret];
          return { secret };
        },
        201,
      );
    if (/^\/secrets\/[^/]+\/reveal$/.test(path))
      return respond("revealSecret", () => ({ value: api.revealValue }));
    if (/^\/secrets\/[^/]+$/.test(path) && method === "DELETE")
      return respond("deleteSecret", () => {
        const id = path.split("/").pop();
        api.secrets = api.secrets.filter((secret) => secret.id !== id);
        return { ok: true };
      });

    // ---- Threads / topics --------------------------------------------------
    if (path === "/threads" && method === "GET")
      return respond("threads", () => ({ threads: api.threads }));
    if (/^\/(threads|topics)\/[^/]+\/timeline$/.test(path))
      return respond("timeline", () => ({
        events: api.timeline,
        artifacts: {},
        topics: {},
        cards: {},
        documents: {},
        document_revisions: {},
      }));
    if (/^\/(threads|topics)\/[^/]+\/workspace$/.test(path))
      return respond("threadWorkspace", () => ({
        thread_id: api.topic?.id ?? "",
        thread: api.topic,
        topic: api.topic,
        context: {
          recent_events: api.timeline,
          key_artifacts: [],
          open_cards: [],
          documents: api.documents,
        },
      }));
    if (/^\/(threads|topics)\/[^/]+$/.test(path) && method === "GET")
      return respond("thread", () => ({
        thread: api.topic,
        topic: api.topic,
      }));

    // ---- Docs / artifacts / events -----------------------------------------
    if (path === "/docs") return reply({ documents: api.documents });
    if (path === "/artifacts/attachments" && method === "POST")
      return respond("attach", () => {
        const artifact = {
          id: api.attachmentId ?? "artifact-upload-1",
          kind: "file",
          summary: api.attachmentName ?? "attachment.txt",
          original_filename: api.attachmentName ?? "attachment.txt",
          media_type: "text/plain",
          size_bytes: 12,
          created_at: new Date().toISOString(),
        };
        api.artifacts = [...api.artifacts, artifact];
        return { artifact };
      });
    if (path === "/artifacts") return reply({ artifacts: api.artifacts });
    if (path === "/events" && method === "GET")
      return respond("events", () => ({
        events: api.events,
        page_info: api.eventsPageInfo,
      }));
    if (path === "/events" && method === "POST")
      return respond("postEvent", () => {
        const body = request.postDataJSON() ?? {};
        const created = {
          id: `event-new-${api.timeline.length + 1}`,
          ts: new Date().toISOString(),
          actor_id: body.actor_id ?? api.self.actor_id,
          ...body.event,
        };
        api.timeline = [...api.timeline, created];
        return { event: created };
      });

    return reply({ error: { message: `Unmocked route ${path}` } }, 404);
  });

  return api;
}
