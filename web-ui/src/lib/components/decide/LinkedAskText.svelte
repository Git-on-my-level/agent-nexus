<script>
  import { linkifyReviewText } from "$lib/reviewLinks.js";

  let { text } = $props();
  const parts = $derived(linkifyReviewText(text));
</script>

{#each parts as part}{#if part.href}<a
      class="ui-prose-link [overflow-wrap:anywhere]"
      href={part.href}
      target="_blank"
      rel="noopener noreferrer">{part.text}</a
    >{:else}{part.text}{/if}{/each}
