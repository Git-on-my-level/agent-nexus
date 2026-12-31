<script>
  import { fromAction } from "svelte/attachments";
  /**
   * The one page header: serif title, an optional eyebrow above, a meta
   * snippet on the title's baseline (a state badge), a quiet subtitle line
   * below, actions on the right.
   *
   * A title can be content rather than the page's name: an initiative title
   * someone typed can be a paragraph, or a hundred characters of unbroken
   * token. Every title goes through `headline()` and a two-line clamp, so a
   * long one ends at a sentence or a whole word; the full text stays in the
   * tooltip and the accessible name. A short title is untouched.
   */
  import HeadlineText from "$lib/components/ui/HeadlineText.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import { headline, headlineTip } from "$lib/headline.js";

  /** @type {{ title?: string, eyebrow?: import("svelte").Snippet | null, meta?: import("svelte").Snippet | null, subtitle?: import("svelte").Snippet | null, actions?: import("svelte").Snippet | null }} */
  let {
    title = "",
    eyebrow = null,
    meta = null,
    subtitle = null,
    actions = null,
  } = $props();

  const heading = $derived(headline(title));
</script>

<header class="pg-header" data-component="PageHeader">
  <div class="pg-header-main">
    {#if eyebrow}<div class="pg-header-eyebrow">{@render eyebrow()}</div>{/if}
    {#if title}
      <div class="pg-header-title-row">
        <h1
          class="pg-header-title clamp"
          {@attach fromAction(tooltip, () => headlineTip(heading))}
        >
          <HeadlineText h={heading} />
        </h1>
        {#if meta}<div class="min-w-0">{@render meta()}</div>{/if}
      </div>
    {:else if meta}
      <div class="min-w-0">{@render meta()}</div>
    {/if}
    {#if subtitle}<div class="pg-header-meta">{@render subtitle()}</div>{/if}
  </div>
  {#if actions}<div class="pg-header-actions">{@render actions()}</div>{/if}
</header>
