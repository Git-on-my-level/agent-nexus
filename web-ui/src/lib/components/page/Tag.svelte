<script>
  /**
   * Small quiet label: 20px, sunken, ellipsized at 16ch with the full value
   * in `title`. Tones: neutral (default), `ok`, `warn`, `danger`; `strong`
   * raises neutral text to secondary contrast.
   * @type {{ text: string, tone?: string, strong?: boolean, title?: string, onclick?: (event: MouseEvent) => void, pressed?: boolean, children?: import("svelte").Snippet }}
   */
  let {
    text,
    tone = "",
    strong = false,
    title = "",
    onclick,
    pressed,
    children,
  } = $props();
  const cls = $derived(
    `pg-tag${tone ? ` is-${tone}` : ""}${strong ? " is-strong" : ""}`,
  );
</script>

{#if onclick}
  <button
    class={cls}
    type="button"
    title={title || text}
    aria-pressed={pressed}
    {onclick}
    >{@render children?.()}<span class="pg-tag-text" translate="no">{text}</span
    ></button
  >
{:else}
  <span class={cls} title={title || text}
    >{@render children?.()}<span class="pg-tag-text" translate="no">{text}</span
    ></span
  >
{/if}
