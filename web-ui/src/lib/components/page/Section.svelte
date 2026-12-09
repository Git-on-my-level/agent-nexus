<script>
  /**
   * An unboxed section: a quiet label row (label, count, optional action)
   * and content. `quiet` renders a one-line tertiary note instead of
   * content, which is how an empty section collapses.
   * @type {{ label: string, count?: number | string | null, id?: string, class?: string, quiet?: string, action?: import("svelte").Snippet, children?: import("svelte").Snippet, rest?: Record<string, any> }}
   */
  let {
    label,
    count = null,
    id = "",
    class: extra = "",
    quiet = "",
    action,
    children,
    ...rest
  } = $props();
  const headingId = $derived(id ? `${id}-label` : undefined);
</script>

<section
  class="pg-section {extra}"
  id={id || undefined}
  aria-labelledby={headingId}
  {...rest}
>
  <div class="pg-section-head">
    <h2 class="pg-section-label" id={headingId}>{label}</h2>
    {#if count !== null && count !== ""}<span class="pg-section-count"
        >{count}</span
      >{/if}
    {#if action}<span class="pg-section-action">{@render action()}</span>{/if}
  </div>
  {#if quiet}
    <p class="pg-section-quiet">{quiet}</p>
  {:else}
    {@render children?.()}
  {/if}
</section>
