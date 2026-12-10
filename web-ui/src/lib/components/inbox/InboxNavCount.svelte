<script>
  import { untrack } from "svelte";
  import { browser } from "$app/environment";
  import { coreClient } from "$lib/coreClient";
  import { readerScope } from "$lib/readerScope.js";
  import {
    watchWorkspaceInbox,
    workspaceInboxStore,
  } from "$lib/workspaceInbox.js";

  /**
   * How many threads need the reader, beside Inbox in the shell nav. Reads
   * the same store the Inbox page renders, so the badge and the list agree.
   * The exact number, never "99+". Zero renders nothing.
   */
  let { workspace = "", enabled = false, variant = "sidebar" } = $props();

  let store = $state(null);

  $effect(() => {
    if (!browser) return;
    const next =
      enabled && workspace
        ? workspaceInboxStore({ scope: $readerScope })
        : null;
    store = next;
    if (!next) return;
    untrack(() => {
      if (!next.loaded && !next.loading) void next.refresh({ quiet: true });
    });
    return watchWorkspaceInbox(next, coreClient);
  });

  const count = $derived(store?.countFor("inbox", "all") ?? 0);
  const text = $derived(count > 0 ? String(count) : "");
</script>

{#if text}
  {#if variant === "rail"}
    <span aria-label={`${count} need you`} data-inbox-nav-count>{text}</span>
  {:else if variant === "bottom"}
    <span
      class="absolute left-1/2 top-1 ml-1.5 min-w-4 rounded-full bg-accent-solid px-1 text-center text-[10px] font-semibold leading-4 text-on-accent tabular-nums"
      aria-label={`${count} need you`}
      data-inbox-nav-count>{text}</span
    >
  {:else}
    <span
      class="ml-auto shrink-0 rounded-full bg-accent-soft px-1.5 text-micro font-medium tabular-nums text-accent-text"
      aria-label={`${count} need you`}
      data-inbox-nav-count>{text}</span
    >
  {/if}
{/if}
