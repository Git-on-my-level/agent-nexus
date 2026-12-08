<script>
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * Muted icon + one line + optional single action. Never boxed.
   * @type {{ text: string, icon?: string, centered?: boolean, action?: import("svelte").Snippet }}
   */
  let { text, icon = "", centered = false, action } = $props();
</script>

<div class="pg-empty" class:is-centered={centered}>
  {#if icon}<Icon name={icon} />{/if}
  <span>{text}</span>
  {@render action?.()}
</div>
