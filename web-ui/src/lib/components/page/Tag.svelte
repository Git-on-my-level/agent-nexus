<script>
  /**
   * Small quiet label: 20px, sunken, ellipsized at 20ch with the full value
   * in `title`. Tones: neutral (default), `ok`, `warn`, `danger`; `strong`
   * raises neutral text to secondary contrast. `tail` keeps a long
   * `a-b-c` label's last `-token` whole and cuts the head instead, so
   * `notebook-pro` and `notebook-air` never both read `notebook-…`.
   * @type {{ text: string, tone?: string, strong?: boolean, title?: string, tail?: boolean, onclick?: (event: MouseEvent) => void, pressed?: boolean, children?: import("svelte").Snippet }}
   */
  let {
    text,
    tone = "",
    strong = false,
    title = "",
    tail = false,
    onclick,
    pressed,
    children,
  } = $props();
  const cls = $derived(
    `pg-tag${tone ? ` is-${tone}` : ""}${strong ? " is-strong" : ""}`,
  );
  const parts = $derived(splitTail(text, tail));

  /** Head and `-tail` of a label worth splitting, else null. */
  function splitTail(value, on) {
    const s = String(value ?? "");
    const cut = s.lastIndexOf("-");
    if (!on || s.length <= 12 || cut <= 0) return null;
    return { head: s.slice(0, cut), tail: s.slice(cut) };
  }
</script>

{#snippet label()}
  {#if parts}<span class="pg-tag-text is-split" translate="no"
      ><span class="pg-tag-head">{parts.head}</span><span class="pg-tag-tail"
        >{parts.tail}</span
      ></span
    >{:else}<span class="pg-tag-text" translate="no">{text}</span>{/if}
{/snippet}

{#if onclick}
  <button
    class={cls}
    type="button"
    title={title || text}
    aria-pressed={pressed}
    {onclick}>{@render children?.()}{@render label()}</button
  >
{:else}
  <span class={cls} title={title || text}
    >{@render children?.()}{@render label()}</span
  >
{/if}
