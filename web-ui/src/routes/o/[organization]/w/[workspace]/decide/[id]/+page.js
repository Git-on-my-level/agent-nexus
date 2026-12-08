import { redirectTo } from "$lib/legacyRedirect.js";

/** A Decide permalink opens the same id in the threaded Inbox. */
export function load({ params, url }) {
  redirectTo(params, url, `/inbox/${encodeURIComponent(params.id)}`);
}
