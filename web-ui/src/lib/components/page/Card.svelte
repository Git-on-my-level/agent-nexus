<script>
  /**
   * Reserved for floating, interactive or visual surfaces only: forms,
   * board cards, charts, code blocks. Everything else is unboxed.
   * @type {{ class?: string, children?: import("svelte").Snippet }}
   */
  let { class: extra = "", children } = $props();
</script>

<div class="pg-card {extra}">{@render children?.()}</div>
