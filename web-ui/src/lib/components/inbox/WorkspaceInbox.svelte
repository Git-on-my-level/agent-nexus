<script>
  import { onMount, untrack } from "svelte";
  import { browser } from "$app/environment";
  import { page } from "$app/stores";
  import { replaceState } from "$app/navigation";
  import { authenticatedAgent } from "$lib/authSession.js";
  import {
    actorRegistry,
    lookupActorDisplayName,
    principalRegistry,
    selectedActorId,
  } from "$lib/actorSession";
  import { hostedSession } from "$lib/extensions/accountSession.js";
  import { computeWorkspaceShellIdentity } from "$lib/workspaceShellIdentity.js";
  import { coreClient } from "$lib/coreClient";
  import { readerScope } from "$lib/readerScope.js";
  import { bindWorkspaceHref, workspacePath } from "$lib/workspacePaths";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import {
    normalizeMailbox,
    rowKey,
    splitRowKey,
  } from "$lib/inboxThreadModel.js";
  import {
    watchWorkspaceInbox,
    workspaceInboxStore,
  } from "$lib/workspaceInbox.js";
  import InboxShell from "./InboxShell.svelte";

  /**
   * The single-workspace threaded Inbox page. `/inbox` and `/inbox/<id>`
   * both render this; selecting a thread rewrites the URL in place (no
   * navigation), so the list, scroll and drafts stay put.
   * @type {{ threadId?: string }}
   */
  let { threadId = "" } = $props();

  const organization = $page.params.organization;
  const workspace = $page.params.workspace;
  const href = bindWorkspaceHref(organization, workspace);
  const workspaceKey = `${organization}/${workspace}`;

  function syncUrl(key) {
    const id = key ? splitRowKey(key).threadId : "";
    const box = store.mailbox === "inbox" ? "" : `?box=${store.mailbox}`;
    const next = href(
      id ? `/inbox/${encodeURIComponent(id)}${box}` : `/inbox${box}`,
    );
    try {
      replaceState(next, {});
    } catch {
      /* Before the router is ready; the next selection writes the URL. */
    }
  }

  const store = workspaceInboxStore({
    scope: $readerScope,
    label: $page.data?.workspace?.label || workspace,
    onSelect: syncUrl,
  });

  // The same identity the workspace shell shows: the account's own name on
  // hosted, never a machine-minted handle like `external.4f…` ("E4").
  const actorName = $derived.by(() => {
    const id = $authenticatedAgent?.actor_id || $selectedActorId || "";
    const resolved = id
      ? lookupActorDisplayName(id, $actorRegistry, $principalRegistry)
      : "";
    return !resolved || resolved === id || resolved === "Unknown actor"
      ? ""
      : resolved;
  });
  const me = $derived.by(() => {
    const identity = computeWorkspaceShellIdentity({
      hostedMode: $page.data?.shellCapabilities?.mode === "hosted",
      hostedSession: $hostedSession,
      selectedActorName: actorName,
      authenticatedAgent: $authenticatedAgent,
    });
    return {
      name: identity.primaryLabel,
      initials: identity.initials,
      secondary: [identity.secondaryLabel, $page.data?.workspace?.label]
        .filter(Boolean)
        .join(" · "),
    };
  });

  const links = {
    get workspace() {
      return $page.params.workspace ?? "";
    },
    // The rail head names this workspace and switches to another's Inbox,
    // as every other workspace page's rail does.
    get switcher() {
      return {
        workspaces: $page.data?.workspaces ?? [],
        current: $page.data?.workspace ?? {
          slug: workspace,
          organizationSlug: organization,
        },
        href: (ws) => workspacePath(ws.organizationSlug, ws.slug, "/inbox"),
      };
    },
    watch: href("/watch"),
    access: href("/access"),
    nav: [
      { label: "Watch", href: href("/watch"), icon: "eye", tour: "watch" },
      {
        label: "Initiatives",
        href: href("/initiatives"),
        icon: "layers",
        tour: "initiatives",
      },
      { label: "Docs", href: href("/docs"), icon: "doc", tour: "docs" },
      {
        label: "Agents",
        href: href("/agents"),
        icon: "agents",
        tour: "agents",
        count: "agents-working",
      },
    ],
    more: [
      { label: "Access", href: href("/access"), icon: "key" },
      {
        label: "Ask preferences",
        href: href("/decide/preferences"),
        icon: "sliders",
      },
      { label: "Secrets", href: href("/secrets"), icon: "shield" },
      { label: "Integrations", href: href("/integrations"), icon: "plug" },
      { label: "Notifications", href: href("/notifications"), icon: "bell" },
      { label: "Archive", href: href("/archive"), icon: "archive" },
      { label: "Settings", href: href("/more"), icon: "settings" },
    ],
    subject: (ref) => href(`/r/${encodeURIComponent(ref)}`),
    // A verified run on a waiting thread's wake: the agent's page, that run.
    run: ({ agentId, runId }) =>
      href(
        `/agents/${encodeURIComponent(agentId)}?run=${encodeURIComponent(runId)}#runs`,
      ),
    thread: (row) => href(`/inbox/${encodeURIComponent(row?.thread_id ?? "")}`),
    promoteRuling: (entry) =>
      href(
        `/decide/preferences?promote=${encodeURIComponent(entry?.id ?? "")}`,
      ),
  };

  usePageTitle(() =>
    store.countFor("inbox", "all")
      ? `Inbox · ${store.countFor("inbox", "all")}`
      : "Inbox",
  );

  const box = $page.url.searchParams.get("box");
  if (box) store.mailbox = normalizeMailbox(box);
  const initiative = $page.url.searchParams.get("initiative");
  if (initiative) store.query = initiative;
  // "New thread" in the rail on any other page lands here with ?compose=1.
  if ($page.url.searchParams.get("compose") === "1") store.modal = "compose";

  // A deep link opens its thread and shows the mailbox it lives in.
  $effect(() => {
    if (!browser) return;
    const id = threadId;
    if (!id) return;
    const key = rowKey(workspaceKey, id);
    untrack(() => {
      if (store.selectedKey === key) return;
      void store.select(key, { push: false }).then(() => {
        const mailbox = store.details[key]?.row?.mailbox;
        if (store.selectedKey === key && mailbox && mailbox !== store.mailbox) {
          store.mailbox = mailbox;
          void store.refresh({ quiet: true, detail: false });
        }
      });
    });
  });

  onMount(() => watchWorkspaceInbox(store, coreClient));
</script>

<InboxShell {store} {links} {me} />
