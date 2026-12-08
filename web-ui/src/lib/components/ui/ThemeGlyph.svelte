<script>
  import Icon from "./Icon.svelte";

  /**
   * The appearance toggle's glyph: a sun while the page is dark (switch to
   * light), a moon while it is light. It follows the `data-theme` actually
   * painted on <html> rather than a store, so it can never disagree with
   * what the reader sees — not before hydration, not on a server render, and
   * not when something else set the attribute.
   */
</script>

<span class="theme-glyph theme-glyph--to-light" data-theme-glyph="sun"
  ><Icon name="sun" /></span
><span class="theme-glyph theme-glyph--to-dark" data-theme-glyph="moon"
  ><Icon name="moon" /></span
>

<style>
  .theme-glyph {
    display: inline-flex;
    align-items: center;
  }
  .theme-glyph--to-light {
    display: none;
  }
  :global(:root[data-theme="dark"]) .theme-glyph--to-light {
    display: inline-flex;
  }
  :global(:root[data-theme="dark"]) .theme-glyph--to-dark {
    display: none;
  }
</style>
