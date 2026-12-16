<script>
  /**
   * The text of a `headline()`: the short title for the eye and the full
   * one for a screen reader, which gets nothing from the tooltip layer
   * (`aria-hidden`). Put it inside the element that carries the tooltip.
   *
   * The wrapper is the sr-only copy's containing block. Without it the copy
   * is positioned against some far ancestor and escapes a scrolling board's
   * clip, widening the page by however far off-screen the card sits.
   */
  /** @type {{ h: { text: string, full: string, cut: boolean } }} */
  let { h } = $props();
</script>

{#if h.cut}<span class="relative"
    ><span aria-hidden="true">{h.text}</span><span class="sr-only"
      >{h.full}</span
    ></span
  >{:else}{h.text}{/if}
