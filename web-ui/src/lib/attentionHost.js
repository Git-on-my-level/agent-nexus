import { readable } from "svelte/store";
import { durableDraft } from "./actions/durableDraft.js";
import { createSendJournal, localWorkPersistence } from "./inboxThreadSend.js";
import {
  InboxThreadsStore,
  singleWorkspaceSource,
} from "./inboxThreadsStore.svelte.js";
import { requestMutationSendLock } from "./localWorkStore.js";

/** Absolute external links only. Never interpret a subject ref as a URL. */
export function externalLink(value) {
  if (typeof value !== "string" || !/^https?:\/\//i.test(value)) return null;
  try {
    const url = new URL(value);
    return url.username || url.password ? null : url.href;
  } catch {
    return null;
  }
}

/**
 * Host navigation items that are safe to link: absolute external URLs and
 * same-origin paths. Anything else is dropped.
 * @param {Array<{href: string, label: string, icon?: string}> | undefined} items
 */
export function navLinks(items) {
  return (items ?? []).flatMap((item) => {
    const href =
      externalLink(item.href) ??
      (/^\/(?![/\\])/.test(item.href) ? item.href : null);
    return href ? [{ ...item, href }] : [];
  });
}

/**
 * One host per authenticated inbox. principalKey must be stable and unique
 * across accounts AND inboxes on the origin. Bind the client to that identity.
 * @param {{client: object, principalKey: string,
 * resolveSubjectLink?: (ref: string) => string|null,
 * resolveDashboardLink?: (link: {workspace: string, slug: string,
 * label: string, panel_id: string, entity: string}) => string,
 * me?: {name: string, initials: string, secondary?: string},
 * primaryNav?: Array<{href:string,label:string,icon?:string}>,
 * navItems?: Array<{href:string,label:string,icon?:string}>,
 * signOut?: () => void, rail?: import("svelte").Snippet,
 * onCorrectAnswer?: (entry: object) => void}} host
 */
export function createAttentionHost(host) {
  const { principalKey, client } = host;
  if (!client || typeof principalKey !== "string" || !principalKey.trim())
    throw new Error("Inbox requires a client and principalKey.");
  const key = "desk";
  const scope = JSON.stringify([null, key, principalKey, null]);
  const usable = (candidate) => candidate === scope;
  const source = singleWorkspaceSource({ key, label: "Inbox", client, scope });
  const journal = createSendJournal({
    persistence: localWorkPersistence(usable),
  });
  const store = new InboxThreadsStore(source, { journal });
  const scopeStore = readable(scope);
  return {
    store,
    actions: store.actions,
    links: {
      externalOnly: true,
      subject: (ref) => externalLink(host.resolveSubjectLink?.(ref)),
      dashboard: host.resolveDashboardLink,
    },
    onCorrectAnswer: host.onCorrectAnswer,
    durableDraft: (node, target) =>
      durableDraft(node, target, { scopeStore, usable }),
    recover: () =>
      requestMutationSendLock(scope, async (lease) => {
        if (!store.disposed && lease.isHeld())
          return store.actions.recover(lease);
      }),
  };
}
