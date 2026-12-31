<script>
  /**
   * One 40px list row: lead (dot/avatar) · title · tags · detail · meta ·
   * trailing. A row with `href` is a link; hairline dividers start after
   * the lead slot. `revealTrailing` shows the trailing slot on hover/focus.
   * @type {{
   *   href?: string,
   *   title: string,
   *   tooltip?: string,
   *   detail?: string,
   *   meta?: string,
   *   revealTrailing?: boolean,
   *   lead?: import("svelte").Snippet,
   *   tags?: import("svelte").Snippet,
   *   trailing?: import("svelte").Snippet,
   *   rest?: Record<string, any>,
   * }}
   */
  let {
    href = "",
    title,
    tooltip = "",
    detail = "",
    meta = "",
    revealTrailing = false,
    lead,
    tags,
    trailing,
    ...rest
  } = $props();
</script>

<svelte:element
  this={href ? "a" : "div"}
  class="pg-row"
  href={href || undefined}
  title={tooltip || undefined}
  {...rest}
>
  <span class="pg-row-lead">{@render lead?.()}</span>
  <span class="pg-row-title" translate="no">{title}</span>
  <span class="pg-row-tags">{@render tags?.()}</span>
  <span class="pg-row-detail">{detail}</span>
  <span class="pg-row-meta">{meta}</span>
  <span class={["pg-row-trailing", { "is-reveal": revealTrailing }]}
    >{@render trailing?.()}</span
  >
</svelte:element>
