<script>
  /**
   * The text of a `headline()`: the short title for the eye and the full
   * one for a screen reader, which gets nothing from the tooltip layer
   * (`aria-hidden`). Put it inside the element that carries the tooltip.
   */
  /** @type {{ h: { text: string, full: string, cut: boolean } }} */
  let { h } = $props();
</script>

{#if h.cut}<span aria-hidden="true">{h.text}</span><span class="sr-only"
    >{h.full}</span
  >{:else}{h.text}{/if}
