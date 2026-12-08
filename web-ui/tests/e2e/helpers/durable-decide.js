export const ACTOR = "actor-durable-e2e";
export const ITEM = {
  id: "inbox-durable",
  ref: "inbox:inbox-durable",
};
export const LIST = "/o/local/w/local/inbox";
export const URL = `${LIST}/${ITEM.id}`;
export const ROW = `[data-thread-key$="${ITEM.id}"]`;
export const PREFERENCES = "/o/local/w/local/decide/preferences";

const AGENT = {
  id: "agent:codex",
  display: "codex",
  host: "qa",
  wake_state: "online",
};

function inboxThread() {
  const decision = BRIEF.decisions[0];
  return {
    thread_id: ITEM.id,
    ref: ITEM.ref,
    subject: decision.title,
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: AGENT,
    last_activity_at: decision.created_at,
  };
}

/** One ask in a brief.v1 document, enough for Decide to render a row. */
export const BRIEF = {
  schema: "brief.v1",
  generated_at: new Date().toISOString(),
  principal: { id: "human:operator", display: "Operator", kind: "human" },
  decisions: [
    {
      ref: ITEM.ref,
      kind: "ask",
      inbox_item_id: ITEM.id,
      title: "Choose the rollout window",
      body: "Which window should we use?",
      requested_by: { id: "agent:codex", display: "codex" },
      created_at: new Date().toISOString(),
      decide_by: null,
      overdue_for_seconds: null,
      blocks: [],
      subject: null,
      proposals: ["Use the Monday window.", "Wait until Thursday."],
      blocks_count: 0,
      age_seconds: 60,
    },
  ],
  initiatives: [],
  your_asks: [],
  answered_for_you: [],
  truncated: {
    decisions: false,
    initiatives: false,
    your_asks: false,
    answered_for_you: false,
  },
};

const json = (route, body, status = 200) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

/**
 * Stub the brief and the threaded inbox. `send` answers reply and decide
 * (`inboxThreadSend.js`); the old `/inbox/{id}/respond` route stays for
 * callers that still post it.
 */
export async function setup(context, send) {
  await context.addInitScript((actor) => {
    localStorage.setItem("anx_ui_actor_id:local", actor);
    localStorage.setItem("workspaceTourSeen.local", "1");
  }, ACTOR);
  await context.route(/\/actors(?:\?.*)?$/, (route) =>
    json(route, {
      actors: [
        {
          id: ACTOR,
          display_name: "Reader",
          tags: ["human"],
          principal_kind: "human",
        },
      ],
    }),
  );
  await context.route(
    /\/(?:stream\/(?:events|inbox)|inbox\/stream)(?:\?.*)?$/,
    (route) =>
      route.fulfill({
        status: 200,
        contentType: "text/event-stream",
        body: "",
      }),
  );
  await context.route(
    (url) => url.pathname === "/brief",
    (route) =>
      json(route, { ...BRIEF, generated_at: new Date().toISOString() }),
  );
  const thread = inboxThread();
  await context.route(
    (url) => url.pathname === "/inbox/threads",
    (route) => {
      if (route.request().method() !== "GET") return send(route);
      const mailbox =
        new globalThis.URL(route.request().url()).searchParams.get("mailbox") ||
        "inbox";
      return json(route, {
        threads: thread.mailbox === mailbox ? [thread] : [],
        counts: {
          inbox: 1,
          waiting: 0,
          snoozed: 0,
          done: 0,
          waiting_active: 0,
        },
        agents: [AGENT],
        default_recipient_actor_id: AGENT.id,
        next_cursor: "",
      });
    },
  );
  await context.route(
    (url) => url.pathname === `/inbox/threads/${ITEM.id}`,
    (route) => {
      if (route.request().method() !== "GET") return send(route);
      return json(route, {
        thread,
        entries: [
          {
            id: "m1",
            kind: "message",
            body: BRIEF.decisions[0].body,
            actor: { ...AGENT, kind: "agent" },
            created_at: BRIEF.decisions[0].created_at,
          },
        ],
        agents: [AGENT],
        participants: [],
        summary_text: "",
        child_threads: [],
        context: null,
      });
    },
  );
  await context.route(
    (url) =>
      url.pathname === `/inbox/threads/${ITEM.id}/reply` ||
      url.pathname === `/inbox/threads/${ITEM.id}/decide` ||
      url.pathname === `/inbox/${ITEM.id}/respond`,
    send,
  );
}
