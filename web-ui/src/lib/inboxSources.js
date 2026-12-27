export function isDeskWorkspace(store, key, workspace = store.workspace(key)) {
  return Boolean(
    workspace?.deskEnabled || store.perWorkspace?.[key]?.desk_enabled,
  );
}

/**
 * Single-workspace source for `InboxThreadsStore`: one client, counts and
 * agents straight from `GET /inbox/threads`.
 */
export function singleWorkspaceSource({
  key,
  label,
  organizationSlug,
  workspaceSlug,
  client,
  scope = "",
}) {
  return {
    unified: false,
    workspaces: [
      { key, label, deskEnabled: true, hue: 1, organizationSlug, workspaceSlug, client, scope },
    ],
    async listThreads({ mailbox, q, filter, signal }) {
      const body = await client.list({
        mailbox,
        q,
        filter,
        limit: 100,
        signal,
      });
      return {
        threads: (body?.threads ?? []).map((t) => ({
          ...t,
          workspaceKey: key,
        })),
        counts: body?.counts,
        perWorkspace: {
          [key]: {
            counts: body?.counts,
            agents: body?.agents ?? [],
            default_recipient_actor_id: body?.default_recipient_actor_id ?? "",
            source: "live",
          },
        },
      };
    },
  };
}
