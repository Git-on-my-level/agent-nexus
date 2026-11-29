<script>
  let {
    shown = 0,
    total = 0,
    truncated = false,
    loading = false,
    done = false,
    error = false,
    onmore,
  } = $props();
</script>

{#if truncated}
  <p
    class="border-t border-line-subtle px-4 py-3 text-micro text-fg-muted"
    data-decide-more
  >
    {#if total > 0}
      Showing {shown} of {total}.
    {:else}
      Showing {shown}. More are waiting.
    {/if}
    {#if !done}
      <button
        type="button"
        class="ml-2 inline-flex min-h-11 items-center font-medium text-accent-text disabled:opacity-60"
        data-decide-load-more
        disabled={loading}
        onclick={() => onmore?.()}
      >
        {loading ? "Loading…" : "Load more"}
      </button>
    {/if}
    {#if error}
      <span class="ml-2">Couldn’t load more.</span>
    {/if}
  </p>
{/if}
