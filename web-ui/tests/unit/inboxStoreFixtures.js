import { vi } from "vitest";
import {
  InboxThreadsStore,
  singleWorkspaceSource,
} from "../../src/lib/inboxThreadsStore.svelte.js";
import { createSendJournal } from "../../src/lib/inboxThreadSend.js";

export const WS = "acme/omi";
export const KEY = (id) => `${WS}|${id}`;
export const claude = {
  id: "actor:claude",
  display: "claude",
  host: "dev-box",
  wake_state: "online",
};
export const codex = {
  id: "actor:codex",
  display: "codex",
  host: "dev-box",
  wake_state: "online",
};

export function thread(id, extra = {}) {
  return {
    thread_id: id,
    ref: `thread:${id}`,
    subject: `Subject ${id}`,
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: claude,
    last_activity_at: "2026-12-07T10:00:00Z",
    ...extra,
  };
}

export function detailOf(t, entries = []) {
  return { thread: t, entries, agents: [claude, codex], context: null };
}

/** An in-memory core with the threaded inbox contract. */
export function fakeCore(initial) {
  const threads = new Map(initial.map((t) => [t.thread_id, t]));
  const calls = [];
  const move = (id, patch) => {
    threads.set(id, { ...threads.get(id), ...patch });
    return detailOf(threads.get(id));
  };
  const client = {
    list: vi.fn(async ({ mailbox }) => {
      const all = [...threads.values()];
      const counts = {
        inbox: 0,
        waiting: 0,
        fyi: 0,
        snoozed: 0,
        done: 0,
        waiting_active: 0,
      };
      for (const t of all) counts[t.mailbox] += 1;
      return {
        threads: all.filter((t) => t.mailbox === mailbox),
        counts,
        agents: [claude, codex],
        default_recipient_actor_id: claude.id,
      };
    }),
    get: vi.fn(async (id) => detailOf(threads.get(id))),
    read: vi.fn(async (id, body) => {
      calls.push(["read", id, body]);
      threads.set(id, { ...threads.get(id), unread: body.unread });
      return { thread_id: id, unread: body.unread };
    }),
    reply: vi.fn(async (id, body) => {
      calls.push(["reply", id, body]);
      return move(id, { mailbox: "waiting", turn: "waiting_on_agent" });
    }),
    decide: vi.fn(async (id, body) => {
      calls.push(["decide", id, body]);
      return move(id, { mailbox: "waiting" });
    }),
    note: vi.fn(async (id, body) => {
      calls.push(["note", id, body]);
      return move(id, {});
    }),
    resolve: vi.fn(async (id, body) => {
      calls.push(["resolve", id, body]);
      return move(id, { mailbox: "done", turn: "none" });
    }),
    reopen: vi.fn(async (id, body) => {
      calls.push(["reopen", id, body]);
      return move(id, { mailbox: "inbox" });
    }),
    snooze: vi.fn(async (id, body) => {
      calls.push(["snooze", id, body]);
      return move(id, {
        mailbox: body.until ? "snoozed" : "inbox",
        snoozed_until: body.until ?? "",
      });
    }),
    reroute: vi.fn(async (id, body) => {
      calls.push(["reroute", id, body]);
      return move(id, {
        owner_agent: body.to_actor_id === codex.id ? codex : claude,
      });
    }),
    compose: vi.fn(async (body) => {
      calls.push(["compose", body]);
      const t = thread("new1", { subject: body.subject, mailbox: "waiting" });
      threads.set(t.thread_id, t);
      return detailOf(t);
    }),
    fork: vi.fn(),
  };
  return { client, calls, threads };
}

export function makeStore(core, journal = createSendJournal(), options = {}) {
  const source = singleWorkspaceSource({
    key: WS,
    label: "omi",
    organizationSlug: "acme",
    workspaceSlug: "omi",
    client: core.client,
    scope: "scope",
  });
  return new InboxThreadsStore(source, { journal, ...options });
}

export const flush = async () => {
  for (let i = 0; i < 6; i += 1) await Promise.resolve();
};
