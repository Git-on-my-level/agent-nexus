/**
 * Extra account-menu links for the app rail.
 *
 * The standalone workspace has none. A deployment that wraps the workspace
 * (for example one with its own account or organization pages) may replace
 * this module through its build overlay and return entries of the shape
 * `{ label, href, icon }`, where `icon` is a name from
 * $lib/components/ui/Icon.svelte. They render under the workspace's own
 * settings in the account menu, on every page.
 *
 * @param {{ organizationSlug?: string, workspaceSlug?: string }} [_context]
 * @returns {{ label: string, href: string, icon?: string }[]}
 */
// eslint-disable-next-line no-unused-vars
export const shellLinks = (_context = {}) => [];
