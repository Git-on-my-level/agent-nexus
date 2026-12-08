<script>
  let { filtered, filterTitle, stale, freshness, retry } = $props();
</script>

{#if filtered}
  <p class="text-meta text-fg-muted" data-decide-filter>
    Only decisions for <span class="text-fg"
      >{filterTitle || "this initiative"}</span
    >.
    <a class="ui-prose-link" href="?">Show all</a>
  </p>
{/if}

{#if stale}
  <div
    class="flex flex-wrap items-center gap-2 rounded-md border border-warn bg-warn-soft px-3 py-2 text-meta text-fg"
    role="status"
    data-decide-stale
  >
    <span
      >Couldn’t refresh. Showing what loaded {freshness.replace(
        /^as of /,
        "",
      )}.</span
    >
    <button type="button" class="ui-prose-link" onclick={retry}>Retry</button>
  </div>
{/if}
