import { redirect } from "@sveltejs/kit";
import { workspacePath } from "$lib/workspacePaths";
import { watchRedirect } from "$lib/watchView.js";

/**
 * Watch holds dashboards; initiatives live at `/initiatives`. Old links to
 * Watch's Initiatives tab or its Lanes board land on the Lanes view there.
 */
export function load({ params, url }) {
  const to = watchRedirect(url.searchParams);
  if (to)
    throw redirect(
      307,
      workspacePath(params.organization, params.workspace, `${to}${url.hash}`),
    );
}
