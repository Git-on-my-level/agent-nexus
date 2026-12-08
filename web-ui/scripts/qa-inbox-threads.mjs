/**
 * Threaded Inbox fixtures for the visual scenes. Built from the brief the
 * rest of the QA harness already serves, so a populated brief and an empty
 * one stay in step.
 */

const AGENT = {
  id: "actor-agent-1",
  display: "codex",
  host: "qa",
  wake_state: "online",
};

export const QA_INBOX_SCENES = [
  {
    name: "workspace-inbox-populated",
    path: "/o/local/w/local/inbox",
    workspaceMode: "workspace-default",
    waitFor: async (page) => {
      await page.waitForSelector("[data-thread-key]");
      await page.waitForSelector("text=Review fleet onboarding runbook");
    },
  },
  {
    name: "workspace-inbox-empty",
    path: "/o/local/w/local/inbox",
    workspaceMode: "workspace-default",
    briefState: "empty",
    waitFor: async (page) => {
      await page.waitForSelector(
        '[data-component="InboxZero"], .thread-list-empty',
      );
    },
  },
  {
    name: "workspace-inbox-loading",
    path: "/o/local/w/local/inbox",
    workspaceMode: "workspace-default",
    briefState: "loading",
    waitFor: async (page) => {
      await page.waitForSelector("h2:has-text('Inbox')");
      await page.waitForSelector(".skeleton-row");
    },
  },
  {
    name: "workspace-inbox-error",
    path: "/o/local/w/local/inbox",
    workspaceMode: "workspace-default",
    briefState: "error",
    waitFor: async (page) => {
      await page.waitForSelector('[role="alert"]');
      await page.waitForSelector("text=Try again");
    },
  },
  {
    name: "workspace-inbox-permalink",
    path: "/o/local/w/local/inbox/ask-91",
    workspaceMode: "workspace-default",
    thresholdRatio: 0.018,
    waitFor: async (page) => {
      await page.waitForSelector(
        'h1:has-text("Merge battery-v2 calibration?")',
      );
      await page.waitForSelector("[data-component='ThreadReader']");
    },
  },
];

function threadsFrom(brief, scenario, now) {
  if (
    scenario.briefState === "empty" ||
    scenario.overviewState === "empty" ||
    scenario.overviewState === "first-run"
  )
    return [];
  return (brief?.decisions ?? [])
    .filter((d) => d.inbox_item_id)
    .map((d) => ({
      thread_id: d.inbox_item_id,
      ref: d.ref || `inbox:${d.inbox_item_id}`,
      subject: d.title || "Untitled",
      mailbox: "inbox",
      turn: "needs_human",
      unread: false,
      owner_agent: {
        ...AGENT,
        display: d.requested_by?.display || AGENT.display,
      },
      last_activity_at: d.created_at || now,
      decide_by: d.decide_by || null,
    }));
}

function detail(brief, thread, now) {
  const id = thread.thread_id;
  const decision = (brief?.decisions ?? []).find((d) => d.inbox_item_id === id);
  const options = (decision?.proposals ?? []).map((proposal, index) =>
    typeof proposal === "string"
      ? { label: proposal, recommended: index === 0 }
      : proposal,
  );
  return {
    thread,
    participants: [],
    summary_text: "",
    child_threads: [],
    context: null,
    agents: [thread.owner_agent],
    entries: decision
      ? [
          {
            id: `proposal-${id}`,
            kind: "proposal",
            status: "open",
            title: decision.title,
            situation: decision.body || "",
            actor: {
              id: AGENT.id,
              display: decision.requested_by?.display || AGENT.display,
              kind: "agent",
            },
            created_at: decision.created_at || now,
            inbox_item_id: id,
            proposals: options,
          },
        ]
      : [],
  };
}

/** Answer GET /inbox/threads and GET /inbox/threads/:id. False otherwise. */
export async function fulfillQaInboxThreads(
  route,
  request,
  pathname,
  scenario,
  brief,
  jsonResponse,
  now,
) {
  const list = pathname === "/inbox/threads" && request.method() === "GET";
  const one = pathname.match(/^\/inbox\/threads\/([^/]+)$/);
  if (!list && !(one && request.method() === "GET")) return false;
  if (scenario.briefState === "loading") {
    await new Promise(() => {});
    return true;
  }
  if (scenario.briefState === "error") {
    await route.fulfill(
      jsonResponse(500, { error: { message: "Threads could not be loaded." } }),
    );
    return true;
  }
  const threads = threadsFrom(brief, scenario, now);
  if (list) {
    const mailbox =
      new URL(request.url()).searchParams.get("mailbox") || "inbox";
    const counts = {
      inbox: 0,
      waiting: 0,
      snoozed: 0,
      done: 0,
      waiting_active: 0,
    };
    for (const thread of threads)
      if (counts[thread.mailbox] != null) counts[thread.mailbox] += 1;
    await route.fulfill(
      jsonResponse(200, {
        threads: threads.filter((thread) => thread.mailbox === mailbox),
        counts,
        agents: threads[0]?.owner_agent ? [threads[0].owner_agent] : [],
        default_recipient_actor_id: "",
        next_cursor: "",
      }),
    );
    return true;
  }
  const thread = threads.find(
    (row) => row.thread_id === decodeURIComponent(one[1]),
  );
  await route.fulfill(
    thread
      ? jsonResponse(200, detail(brief, thread, now))
      : jsonResponse(404, { error: { code: "not_found" } }),
  );
  return true;
}
