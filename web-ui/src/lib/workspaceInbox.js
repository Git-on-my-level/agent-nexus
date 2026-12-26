/**
 * The single-workspace threaded Inbox (`/o/<org>/w/<ws>/inbox`): one store
 * per reader scope, kept across route changes so the list, selection and
 * drafts survive leaving for Watch and coming back. Requests carry that
 * workspace's routing headers and actor, never whichever workspace happens
 * to be on screen later.
 */
import { createInboxThreadsClient } from "$lib/api/inboxThreads.js";
import { forgetOwners } from "$lib/inboxComposerGuard.js";
import { buildCoreWorkspaceRoutingHeadersFromSlugs } from "$lib/coreWorkspaceHeadersShared";
import {
  InboxThreadsStore,
  singleWorkspaceSource,
} from "$lib/inboxThreadsStore.svelte.js";
import {
  createSendJournal,
  localWorkPersistence,
} from "$lib/inboxThreadSend.js";
import {
  liveAgentChanges,
  liveWorkspaceEvents,
} from "$lib/liveWorkspaceEvents.js";
import { appPath } from "$lib/workspacePaths";

/** Event types that change a thread's list row, counts or timeline. */
export const INBOX_THREAD_EVENT_TYPES = [
  "message_posted",
  "human_attention_requested",
  "human_attention_responded",
  "human_attention_withdrawn",
  "human_attention_revised",
  "inbox_thread_resolved",
  "inbox_thread_reopened",
  "inbox_thread_snoozed",
  "inbox_thread_rerouted",
  "inbox_thread_forked",
];

const stores = new Map();
const watchers = new Map();

/** @param {string} scope readerScope tuple: [org, workspace, agent, actor] */
function parseScope(scope) {
  try {
    const [organization = "", workspace = "", agent = "", actor = ""] =
      JSON.parse(scope);
    return { organization, workspace, agent, actor };
  } catch {
    return { organization: "", workspace: "", agent: "", actor: "" };
  }
}

function workspaceLocalWorkPersistence() {
  let usableFn = null;
  const ready = import("./localWorkScope.js").then((mod) => {
    usableFn = mod.canUseLocalWorkScope;
  });
  return {
    ...localWorkPersistence((scope) => Boolean(usableFn?.(scope))),
    ready: () => ready,
  };
}

/**
 * @param {{ scope: string, label?: string, onSelect?: (key: string) => void }} options
 * @returns {InboxThreadsStore}
 */
export function workspaceInboxStore({ scope, label = "", onSelect }) {
  let store = stores.get(scope);
  if (!store) {
    const { organization, workspace, actor } = parseScope(scope);
    const client = createInboxThreadsClient({
      resolvePath: (path) => appPath(path),
      headers: () =>
        buildCoreWorkspaceRoutingHeadersFromSlugs({
          organizationSlug: organization,
          workspaceSlug: workspace,
        }),
      actorId: () => actor,
    });
    store = new InboxThreadsStore(
      singleWorkspaceSource({
        key: `${organization}/${workspace}`,
        label: label || workspace,
        organizationSlug: organization,
        workspaceSlug: workspace,
        client,
        scope,
      }),
      {
        journal: createSendJournal({
          persistence: workspaceLocalWorkPersistence(),
        }),
      },
    );
    stores.set(scope, store);
  }
  if (onSelect) store.onSelect = onSelect;
  return store;
}

/**
 * Quietly refresh the list and open thread when an agent replies, a wake
 * state changes or another tab acts. Reference counted per store, so the
 * nav badge and the page share one subscription.
 * @param {InboxThreadsStore} store
 * @param {any} coreClient the browser core client (owns the event stream)
 */
export function watchWorkspaceInbox(store, coreClient) {
  let entry = watchers.get(store);
  if (!entry) {
    const refresh = (events) => store.invalidate(events);
    entry = {
      count: 0,
      stops: [
        liveWorkspaceEvents({
          client: coreClient,
          types: INBOX_THREAD_EVENT_TYPES,
          onChange: refresh,
        }),
        liveAgentChanges({
          client: coreClient,
          skipInitial: true,
          onChange: refresh,
        }),
      ],
    };
    watchers.set(store, entry);
  }
  entry.count += 1;
  return () => {
    if (watchers.get(store) !== entry) return;
    entry.count -= 1;
    if (entry.count > 0) return;
    for (const stop of entry.stops) stop();
    watchers.delete(store);
  };
}

/**
 * Forget cached inbox stores (all on full reset, or only the matching
 * `{ organizationSlug, workspaceSlug }` when a single workspace's session
 * changes so other open workspaces keep their live stores and watchers).
 * @param {{ organizationSlug?: string, workspaceSlug?: string } | null} [filter]
 */
export function resetWorkspaceInboxes(filter = null) {
  if (
    filter &&
    (filter.organizationSlug != null || filter.workspaceSlug != null)
  ) {
    const targetOrg = String(filter.organizationSlug ?? "").trim();
    const targetWs = String(filter.workspaceSlug ?? "").trim();
    for (const [scope, store] of Array.from(stores.entries())) {
      const { organization, workspace } = parseScope(scope);
      if (organization !== targetOrg || workspace !== targetWs) continue;
      const entry = watchers.get(store);
      if (entry) {
        for (const stop of entry.stops) stop();
        watchers.delete(store);
      }
      store.dispose();
      forgetOwners(store);
      stores.delete(scope);
    }
    return;
  }
  for (const entry of watchers.values()) {
    for (const stop of entry.stops) stop();
  }
  watchers.clear();
  for (const store of stores.values()) store.dispose();
  stores.clear();
  forgetOwners();
}
