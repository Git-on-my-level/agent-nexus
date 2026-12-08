<script>
  import { onMount } from "svelte";
  import { browser } from "$app/environment";
  import { page } from "$app/stores";
  import { briefStore, mountBrief } from "$lib/briefStore.js";
  import { findDecision } from "$lib/brief.js";
  import { coreClient } from "$lib/coreClient";
  import { loadDirectDecision } from "$lib/decideDirect.js";
  import {
    onInboxResponseCommitted,
    undoInboxResponse,
  } from "$lib/inboxResponseQueue.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import SkeletonList from "$lib/components/state/SkeletonList.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import DecisionCard from "$lib/components/decide/DecisionCard.svelte";
  import InboxUndoToast from "$lib/components/inbox/InboxUndoToast.svelte";

  /**
   * A decision's permalink. The brief only carries 50 open asks, so an id
   * that is missing there is read on its own. "No longer open" is the
   * server's answer, not the absence of a row in that cap.
   */
  const brief = briefStore();
  let now = $state(Date.now());
  let id = $derived(decodeURIComponent($page.params.id ?? ""));
  let direct = $state({ status: "idle", decision: null });
  let listed = $derived(findDecision($brief.data, id));
  let decision = $derived(
    listed ?? (direct.status === "open" ? direct.decision : null),
  );
  let briefReady = $derived(Boolean($brief.data));
  let inBrief = $derived(Boolean(listed));
  let href = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  usePageTitle(() => decision?.title || "Decision");

  async function reloadDirect() {
    const wanted = id;
    const result = await loadDirectDecision(coreClient, wanted);
    if (wanted === id) direct = result;
  }

  $effect(() => {
    const wanted = id;
    if (!browser || !briefReady || inBrief) {
      direct = { status: "idle", decision: null };
      return;
    }
    let cancelled = false;
    direct = { status: "loading", decision: null };
    loadDirectDecision(coreClient, wanted).then((result) => {
      if (!cancelled) direct = result;
    });
    return () => {
      cancelled = true;
    };
  });

  onMount(() => {
    const stop = mountBrief();
    const stopCommitted = onInboxResponseCommitted(() => {
      if (direct.status === "open") void reloadDirect();
    });
    const clock = setInterval(() => (now = Date.now()), 30_000);
    return () => {
      stopCommitted();
      stop();
      clearInterval(clock);
    };
  });
</script>

<WorkspacePageShell>
  <a class="text-meta text-fg-muted hover:text-fg" href={href("/decide")}
    >← Decide</a
  >
  {#if decision}
    <DecisionCard {decision} variant="full" {now} />
    {#if decision.subject}
      <p class="text-meta text-fg-muted">
        About
        {#if decision.subject.ref.startsWith("card:")}
          <a
            class="ui-prose-link"
            href={href(
              `/initiatives/${encodeURIComponent(decision.subject.ref.slice(5))}`,
            )}>{decision.subject.title || "this initiative"}</a
          >
        {:else}
          <span class="text-fg"
            >{decision.subject.title || decision.subject.ref}</span
          >
        {/if}
      </p>
    {/if}
  {:else if direct.status === "error"}
    <StateError
      title="This decision didn’t load"
      message="Check your connection and try again."
      onretry={() => reloadDirect()}
    />
  {:else if !$brief.data && $brief.error}
    <StateError
      title="This decision didn’t load"
      message="Check your connection and try again."
      retrying={$brief.refreshing}
      onretry={() => brief.refresh({ force: true })}
    />
  {:else if !$brief.data || direct.status === "loading" || direct.status === "idle"}
    <SkeletonList rows={1} />
  {:else}
    <p class="py-10 text-center text-meta text-fg-muted" data-decide-gone>
      This ask is no longer open.
      <a class="ui-prose-link" href={href("/decide")}>Back to Decide</a>
    </p>
  {/if}
</WorkspacePageShell>

<InboxUndoToast onUndo={() => undoInboxResponse()} />
