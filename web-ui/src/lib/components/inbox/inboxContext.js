import { getContext, setContext } from "svelte";

/** Exported for component tests that render one Inbox piece in isolation. */
export const INBOX_CONTEXT_KEY = Symbol("anx-threaded-inbox");
const KEY = INBOX_CONTEXT_KEY;

/**
 * What every Inbox component reads instead of taking a dozen props:
 *
 *   store      InboxThreadsStore (state + reads)
 *   actions    store.actions (writes)
 *   ui         $state object: { mobile, menu, decisionVisible, composerFocus }
 *   openMenu   (kind, anchor, data?) => void
 *   closeMenu  (restoreFocus?) => void
 *   links      { watch, initiatives, docs, agents, access, settings,
 *                preferences, subject(ref, workspaceKey) } hrefs, an
 *                optional dashboard({ workspace, slug, panel_id, entity,
 *                label }) => href replacing /hosted/dashboards/..., and an
 *                optional workspaceWaitCopy(workspaceKey) => string shown
 *                while a cached workspace is slow to answer a thread read
 *   me         { name, initials, secondary? }
 *   moreLinks  account-menu links, already checked by navLinks()
 *   signOut    () => void, or null when the host has no sign-out
 *   theme      ThemeStore
 *
 * @param {any} value
 */
export function setInboxContext(value) {
  setContext(KEY, value);
  return value;
}

/** @returns {any} */
export function inboxContext() {
  return getContext(KEY);
}
