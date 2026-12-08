<script>
  /**
   * The first paint of the Initiatives list before its rows arrive: the
   * placement lanes, or hairline rows, in the places they will land.
   * @type {{ view: string, pendingLabel?: string }}
   */
  let { view, pendingLabel = "Loading initiatives…" } = $props();
</script>

<div aria-busy="true" data-tasks-loading>
  <p class="sr-only" role="status">{pendingLabel}</p>
  {#if view === "board"}
    <div
      class="ui-skeleton-reveal flex gap-3 overflow-hidden"
      aria-hidden="true"
    >
      {#each [3, 2, 1, 2] as cards, column (column)}
        <div class="pg-lane flex w-[13.5rem] shrink-0 flex-col gap-2">
          <span class="block h-2.5 w-16 animate-pulse rounded bg-hover"></span>
          {#each Array.from({ length: cards }, (_, index) => index) as index (index)}
            <span class="pg-card block h-16 animate-pulse"></span>
          {/each}
        </div>
      {/each}
    </div>
  {:else}
    <div class="ui-skeleton-reveal pg-list" aria-hidden="true">
      {#each [62, 48, 70, 40, 56, 44] as width, index (index)}
        <div class="pg-row">
          <span class="pg-row-lead"><i class="pg-dot"></i></span>
          <span
            class="block h-2.5 animate-pulse rounded bg-hover"
            style:width="{width}%"
          ></span>
        </div>
      {/each}
    </div>
  {/if}
</div>
