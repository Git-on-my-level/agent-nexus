<script>
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * Natural-language summary standing in for earlier settled turns.
   * @type {{ summary?: string, hidden: number, open: boolean, onToggle: () => void }}
   */
  let { summary = "", hidden, open, onToggle } = $props();
</script>

<button
  class={["summary-fold", { "is-open": open }]}
  type="button"
  data-component="SummaryFold"
  aria-expanded={open}
  onclick={onToggle}
>
  <span class="summary-fold-text">
    {#if !open}{summary || `${hidden} earlier messages`}{/if}
  </span>
  <span class="summary-fold-toggle">
    {#if open}Hide earlier<Icon name="chevU" />{:else}Show {hidden} earlier<Icon
        name="chevD"
      />{/if}
  </span>
</button>
