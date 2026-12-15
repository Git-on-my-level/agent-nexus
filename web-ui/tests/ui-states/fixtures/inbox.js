/**
 * Deterministic Inbox seed for the UI state matrix. Generic names only: two
 * agents share the name "claude" on different hosts so the picker has to
 * disambiguate them, and one agent is offline.
 */

export const INBOX_PATH = "/o/local/w/local/inbox";

const AT = "2026-12-07T15:00:00Z";

export const AGENTS = [
  {
    id: "actor:claude-notebook",
    display: "claude",
    host: "alex-notebook-pro",
    actor_kind: "agent",
    lifecycle: "active",
    wake_state: "online",
  },
  {
    id: "actor:claude-build",
    display: "claude",
    host: "build-node-01",
    actor_kind: "agent",
    lifecycle: "active",
    wake_state: "online",
  },
  {
    id: "actor:codex",
    display: "codex",
    host: "build-node-01",
    actor_kind: "agent",
    lifecycle: "active",
    wake_state: "online",
  },
  {
    id: "actor:archivist",
    display: "archivist",
    host: "workspace-alpha",
    actor_kind: "agent",
    lifecycle: "active",
    wake_state: "offline",
  },
];

function thread(id, extra = {}) {
  return {
    thread_id: id,
    ref: `thread:${id}`,
    subject: `Subject ${id}`,
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: AGENTS[0],
    last_activity_at: AT,
    ...extra,
  };
}

const PROPOSAL = {
  id: "prop-ship",
  kind: "proposal",
  status: "open",
  title: "Ship the calibration fix?",
  situation: "Rig 4 drifted overnight; the fix is ready behind a flag.",
  actor: { id: AGENTS[0].id, display: "claude", kind: "agent" },
  created_at: AT,
  inbox_item_id: "ask-ship",
  proposals: [{ label: "Ship it", recommended: true }, { label: "Hold" }],
};

const MESSAGE = {
  id: "msg-sweep",
  kind: "message",
  body: "The nightly sweep finished: 42 checks, 0 failures.",
  actor: { id: AGENTS[2].id, display: "codex", kind: "agent" },
  created_at: AT,
};

export function inboxSeed() {
  return {
    inboxAgents: AGENTS.map((a) => ({ ...a })),
    inboxThreads: [
      thread("t-decision", { subject: "Ship the calibration fix?" }),
      thread("t-sweep", {
        subject: "Nightly sweep summary",
        owner_agent: AGENTS[2],
        last_activity_at: "2026-12-07T14:00:00Z",
      }),
      // Only the owner-change transition touches this one.
      thread("t-handoff", {
        subject: "Rotate the signing key",
        owner_agent: AGENTS[2],
        last_activity_at: "2026-12-07T13:00:00Z",
      }),
      thread("t-wait", {
        subject: "Waiting on the rig",
        mailbox: "waiting",
        turn: "waiting_on_agent",
      }),
      thread("t-snooze", {
        subject: "Snoozed note",
        mailbox: "snoozed",
        snoozed_until: "2026-12-20T09:00:00Z",
      }),
    ],
    inboxDetails: {
      "t-decision": { entries: [PROPOSAL] },
      "t-sweep": { entries: [MESSAGE] },
      "t-handoff": { entries: [{ ...MESSAGE, id: "msg-handoff" }] },
    },
  };
}

/**
 * The shared workspace mock plus Core-shaped answers for decide (the
 * proposal is answered and a decision entry recorded, so the pick survives
 * the server echo) and the standing-ruling routes.
 *
 * @param {import("@playwright/test").Page} page
 */
export async function installInboxApi(page, installWorkspaceApi) {
  const api = await installWorkspaceApi(page, inboxSeed());
  api.rulings = [];
  // Registered after the shared mock, so these win.
  await page.route("**/inbox/threads/*/decide", async (route) => {
    const id = decodeURIComponent(
      new URL(route.request().url()).pathname.split("/").at(-2),
    );
    api.calls.push({ name: "inbox:decide", path: id, method: "POST" });
    if (api.hold["inbox:decide"]) await api.hold["inbox:decide"].promise;
    const body = route.request().postDataJSON() ?? {};
    const thread = api.inboxThreads.find((t) => t.thread_id === id);
    Object.assign(thread, { mailbox: "waiting", turn: "waiting_on_agent" });
    const entries = (api.inboxDetails[id]?.entries ?? []).map((e) =>
      e.kind === "proposal" ? { ...e, status: "answered" } : e,
    );
    entries.push({
      id: `decision-${id}`,
      kind: "decision",
      proposal_event_id: PROPOSAL.id,
      chosen_text: body.response_text ?? "",
      can_promote_ruling: true,
      actor: { id: "actor-operator", display: "Operator", kind: "human" },
      created_at: AT,
    });
    api.inboxDetails[id] = { ...api.inboxDetails[id], entries };
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({ thread, entries, agents: api.inboxAgents }),
    });
  });
  await page.route("**/rulings", async (route) => {
    if (route.request().method() === "GET") {
      return route.fulfill({
        contentType: "application/json",
        body: JSON.stringify({ rulings: api.rulings }),
      });
    }
    const ruling = { id: "R-0001", ...route.request().postDataJSON() };
    api.rulings.push(ruling);
    api.calls.push({ name: "createRuling", path: "/rulings", method: "POST" });
    return route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({ ruling }),
    });
  });
  return api;
}
