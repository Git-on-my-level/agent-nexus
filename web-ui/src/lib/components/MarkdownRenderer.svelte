<script>
  import { renderMarkdown } from "$lib/markdown.js";
  import { copyShaFromEvent, wrapCommitShas } from "$lib/markdownSha.js";

  let {
    source = "",
    class: className = "",
    inline = false,
    plain = false,
  } = $props();

  let html = $derived(renderMarkdown(source, { inline, refChips: false }));
  let root = $state();

  $effect(() => {
    void html;
    const host = root;
    if (!host) return;
    wrapCommitShas(host);
      if (plain) untab(host);
  });

  function untab(host) {
    for (const node of host.querySelectorAll(
      "a[href], button, [tabindex]:not([tabindex='-1'])",
    ))
      node.setAttribute("tabindex", "-1");
  }
</script>

{#if html}
  {#if inline}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <span
      bind:this={root}
      class="markdown-rendered {className}"
      onclick={copyShaFromEvent}
      onkeydown={copyShaFromEvent}
    >
      <!-- eslint-disable-next-line svelte/no-at-html-tags -- output is sanitized by renderMarkdown -->
      {@html html}
    </span>
  {:else}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <article
      bind:this={root}
      class="markdown-rendered {className}"
      onclick={copyShaFromEvent}
      onkeydown={copyShaFromEvent}
    >
      <!-- eslint-disable-next-line svelte/no-at-html-tags -- output is sanitized by renderMarkdown -->
      {@html html}
    </article>
  {/if}
{/if}
