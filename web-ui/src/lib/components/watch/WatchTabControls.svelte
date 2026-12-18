<script>
  /**
   * The controls for the Watch tab on screen: pin it, or, once pinned, make
   * it where Watch lands, move it left or right, or unpin it. Reordering is
   * a button, not a drag, so it works the same from a keyboard and a phone.
   *
   * @type {{
   *   pinned: boolean,
   *   index?: number,
   *   count?: number,
   *   onpin: () => void,
   *   onunpin: () => void,
   *   onmove: (to: number) => void,
   *   children?: import("svelte").Snippet,
   * }}
   */
  import Button from "$lib/components/Button.svelte";

  let {
    pinned,
    index = -1,
    count = 0,
    onpin,
    onunpin,
    onmove,
    children,
  } = $props();
</script>

<div
  class="flex flex-wrap items-center justify-end gap-2"
  data-watch-tab-controls
>
  {#if pinned}
    {#if index > 0}
      <span data-watch-tab-first
        ><Button variant="secondary" size="compact" onclick={() => onmove(0)}
          >Make default</Button
        ></span
      >
    {:else if count > 1}
      <span class="text-xs text-tertiary" data-watch-tab-default
        >Watch opens here</span
      >
    {/if}
    {#if count > 1}
      <div class="pg-segmented" role="group" aria-label="Move tab">
        <button
          type="button"
          disabled={index <= 0}
          aria-label="Move tab left"
          onclick={() => onmove(index - 1)}
          data-watch-tab-left>←</button
        >
        <button
          type="button"
          disabled={index >= count - 1}
          aria-label="Move tab right"
          onclick={() => onmove(index + 1)}
          data-watch-tab-right>→</button
        >
      </div>
    {/if}
    <span data-watch-tab-unpin
      ><Button variant="secondary" size="compact" onclick={onunpin}
        >Unpin tab</Button
      ></span
    >
  {:else}
    <span data-watch-tab-pin
      ><Button variant="secondary" size="compact" onclick={onpin}
        >Pin as tab</Button
      ></span
    >
  {/if}
  {@render children?.()}
</div>
