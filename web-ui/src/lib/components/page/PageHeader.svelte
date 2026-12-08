<script>
  /**
   * The one page header: serif title, an optional eyebrow above, a meta
   * snippet on the title's baseline (a state badge), a quiet subtitle line
   * below, actions on the right.
   *
   * `clamp` is for a title that is content rather than the page's name: a
   * title someone typed can be a hundred characters of unbroken token.
   * Clamped to two lines, the full text stays in the tooltip and the
   * accessible name.
   */
  import { tooltip } from "$lib/actions/tooltip.js";

  /** @type {{ title?: string, eyebrow?: import("svelte").Snippet | null, meta?: import("svelte").Snippet | null, subtitle?: import("svelte").Snippet | null, actions?: import("svelte").Snippet | null, clamp?: boolean }} */
  let {
    title = "",
    eyebrow = null,
    meta = null,
    subtitle = null,
    actions = null,
    clamp = false,
  } = $props();
</script>

<header class="pg-header" data-component="PageHeader">
  <div class="pg-header-main">
    {#if eyebrow}<div class="pg-header-eyebrow">{@render eyebrow()}</div>{/if}
    {#if title}
      <div class="pg-header-title-row">
        {#if clamp}
          <h1
            class="pg-header-title is-clamped"
            aria-label={title}
            use:tooltip={title}
          >
            {title}
          </h1>
        {:else}
          <h1 class="pg-header-title">{title}</h1>
        {/if}
        {#if meta}<div class="min-w-0">{@render meta()}</div>{/if}
      </div>
    {:else if meta}
      <div class="min-w-0">{@render meta()}</div>
    {/if}
    {#if subtitle}<div class="pg-header-meta">{@render subtitle()}</div>{/if}
  </div>
  {#if actions}<div class="pg-header-actions">{@render actions()}</div>{/if}
</header>
