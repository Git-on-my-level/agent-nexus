/**
 * A real InboxThreadsStore over an in-memory client, plus the context value
 * the Inbox components read, for rendering one Inbox piece in isolation.
 */
import AgentPicker from "../../src/lib/components/inbox/AgentPicker.svelte";
import LoopFactsCard from "../../src/lib/components/inbox/LoopFactsCard.svelte";
import HandoffPicker from "../../src/lib/components/inbox/HandoffPicker.svelte";
import { draftFromTimeline } from "$lib/promoteRuling.js";
import { vi } from "vitest";

import { INBOX_CONTEXT_KEY } from "../../src/lib/components/inbox/inboxContext.js";
import {
  InboxThreadsStore,
  singleWorkspaceSource,
} from "../../src/lib/inboxThreadsStore.svelte.js";
import { createSendJournal } from "../../src/lib/inboxThreadSend.js";

export const WS = "acme/omi";
export const KEY = (id) => `${WS}|${id}`;

export function inboxHarness({ agents = [], defaultRecipient = "" } = {}) {
  const client = {
    list: vi.fn(async () => ({
      threads: [],
      counts: {},
      agents,
      default_recipient_actor_id: defaultRecipient,
    })),
    get: vi.fn(),
    read: vi.fn(async () => ({})),
    decide: vi.fn(async () => null),
    reply: vi.fn(async () => null),
    createStandingRuling: vi.fn(async (body) => ({
      ruling: { id: "R-1", question: "Q", kind: body.kind },
    })),
  };
  const store = new InboxThreadsStore(
    singleWorkspaceSource({
      key: WS,
      label: "omi",
      organizationSlug: "acme",
      workspaceSlug: "omi",
      client,
      scope: JSON.stringify(["acme", "omi", "human:alex"]),
    }),
    { journal: createSendJournal() },
  );
  store.perWorkspace = {
    [WS]: { agents, default_recipient_actor_id: defaultRecipient },
  };
  const actions = { ...store.actions, pick: vi.fn(store.actions.pick) };
  const ui = { menu: null, promote: null, promoted: {} };
  const links = {
    subject: (ref) => `/r/${encodeURIComponent(ref)}`,
    promoteRuling: (entry) => `/decide/preferences?promote=${entry.id}`,
  };
  const context = new Map([
    [
      INBOX_CONTEXT_KEY,
      {
        AgentPicker,
        LoopFactsCard,
        HandoffPicker,
        draftFromTimeline,
        durableDraft: () => ({}),
        store,
        actions,
        links,
        ui,
        me: { name: "You", initials: "Y" },
        openMenu: vi.fn(),
        closeMenu: vi.fn(),
      },
    ],
  ]);
  /** Put a thread and its detail on screen. */
  function show(thread, detail = {}) {
    const key = KEY(thread.thread_id);
    store.applyDetail(key, { thread, entries: [], agents, ...detail });
    store.selectedKey = key;
    return key;
  }
  return { store, client, actions, ui, links, context, show };
}
