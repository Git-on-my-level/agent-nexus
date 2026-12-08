import { redirectTo } from "$lib/legacyRedirect.js";

/** Decide became the threaded Inbox; old links still land there. */
export function load({ params, url }) {
  redirectTo(params, url, "/inbox");
}
