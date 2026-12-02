<script>
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Time from "$lib/time/Time.svelte";

  /** Auth audit events as sentences; eight first, then more, then older pages. */
  const PREVIEW = 8;

  let {
    events = [],
    cursor = "",
    status = "idle",
    error = "",
    forbidden = false,
    now = Date.now(),
    sentence = (event) => event.event_type,
    onloadmore = async () => {},
  } = $props();

  let showAll = $state(false);
  let loadingMore = $state(false);
  let loadError = $state("");
  let visible = $derived(showAll ? events : events.slice(0, PREVIEW));

  async function loadMore() {
    if (loadingMore || !cursor) return;
    loadingMore = true;
    loadError = "";
    try {
      await onloadmore();
    } catch {
      loadError = "More events did not load.";
    } finally {
      loadingMore = false;
    }
  }
</script>

<section aria-labelledby="audit-title">
  <h2 id="audit-title" class="mb-2 text-meta font-semibold text-fg">
    Recent access events
  </h2>
  {#if status === "error"}
    <p class="rounded-md bg-danger-soft px-3 py-2 text-meta text-danger-text">
      {error}
    </p>
  {:else if forbidden}
    <p class="text-meta text-fg-muted" data-audit-forbidden>
      Only workspace administrators can see access events.
    </p>
  {:else if status === "ready"}
    {#if events.length}
      <ol class="overflow-hidden rounded-md border border-line bg-bg-soft">
        {#each visible as event (event.event_id)}
          <li
            class="group/audit flex items-center gap-3 border-t border-line-subtle px-4 py-1.5 first:border-t-0"
            data-audit-event={event.event_type}
          >
            <p
              class="min-w-0 flex-1 text-meta text-fg [overflow-wrap:anywhere]"
            >
              {sentence(event)}
            </p>
            <span class="shrink-0 text-micro text-fg-muted"
              ><Time value={event.occurred_at} {now} /></span
            >
            <span
              class="shrink-0 opacity-0 transition-opacity focus-within:opacity-100 group-hover/audit:opacity-100"
              ><CopyButton
                value={event.event_id}
                label="Copy event id"
                iconOnly
              /></span
            >
          </li>
        {/each}
      </ol>
      {#if events.length > PREVIEW || cursor}
        <div class="mt-2 flex gap-3">
          {#if !showAll && events.length > PREVIEW}
            <button
              class="text-micro text-fg-muted hover:text-fg max-sm:min-h-11"
              type="button"
              onclick={() => (showAll = true)}
              >Show {events.length - PREVIEW} more</button
            >
          {:else if cursor}
            <button
              class="text-micro text-fg-muted hover:text-fg disabled:opacity-50 max-sm:min-h-11"
              type="button"
              disabled={loadingMore}
              onclick={loadMore}
              >{loadingMore ? "Loading…" : "Load older events"}</button
            >
          {/if}
        </div>
      {/if}
      {#if loadError}
        <p class="mt-2 text-micro text-danger-text" role="alert">
          {loadError}
        </p>
      {/if}
    {:else}
      <p
        class="rounded-md border border-line bg-bg-soft px-4 py-3 text-meta text-fg-muted"
      >
        No access events yet.
      </p>
    {/if}
  {/if}
</section>
