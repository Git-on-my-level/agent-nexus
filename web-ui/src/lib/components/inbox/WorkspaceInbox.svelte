<script>
  import { onMount, untrack } from "svelte";
  import { browser } from "$app/environment";
  import { page } from "$app/stores";
  import { replaceState } from "$app/navigation";
  import { authenticatedAgent } from "$lib/authSession.js";
  import { coreClient } from "$lib/coreClient";
  import { readerScope } from "$lib/readerScope.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import {
    initials,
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

  const name = $derived(
    String(
      $authenticatedAgent?.username ||
        $authenticatedAgent?.display_name ||
        "You",
    ),
  );
  const me = $derived({ name, initials: initials(name) });

  const links = {
    watch: href("/watch"),
    more: [
      { label: "Initiatives", href: href("/initiatives"), icon: "layers" },
      { label: "Docs", href: href("/docs"), icon: "doc" },
      { label: "Agents", href: href("/agents"), icon: "agents" },
      { label: "Access", href: href("/access"), icon: "key" },
      { label: "Settings", href: href("/more"), icon: "settings" },
      {
        label: "Ask preferences",
        href: href("/decide/preferences"),
        icon: "sliders",
      },
    ],
    subject: (ref) => href(`/r/${encodeURIComponent(ref)}`),
    thread: (row) => href(`/inbox/${encodeURIComponent(row?.thread_id ?? "")}`),
    promoteRuling: (entry) =>
      href(
        `/decide/preferences?promote=${encodeURIComponent(entry?.id ?? "")}`,
      ),
  };

  usePageTitle(() =>
    store.counts.inbox ? `Inbox · ${store.counts.inbox}` : "Inbox",
  );

  const box = $page.url.searchParams.get("box");
  if (box) store.mailbox = normalizeMailbox(box);
  const initiative = $page.url.searchParams.get("initiative");
  if (initiative) store.query = initiative;

  // A deep link opens its thread and shows the mailbox it lives in.
  $effect(() => {
    if (!browser) return;
    const id = threadId;
    if (!id) return;
    const key = rowKey(workspaceKey, id);
    untrack(() => {
      if (store.selectedKey === key) return;
      store.select(key, { push: false });
      void store.loadDetail(key).then(() => {
        const mailbox = store.details[key]?.row?.mailbox;
        if (mailbox && mailbox !== store.mailbox) {
          store.mailbox = mailbox;
          void store.refresh({ quiet: true });
        }
      });
    });
  });

  onMount(() => watchWorkspaceInbox(store, coreClient));
</script>

<InboxShell {store} {links} {me} />
