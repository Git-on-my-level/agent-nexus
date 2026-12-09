<script>
  import Tag from "$lib/components/page/Tag.svelte";
  import { docTags, isHttpUrl } from "./docText.js";

  /**
   * A document's source (a link when it is a URL and `sourceAsLink`) and its
   * tags as quiet `Tag`s; `knowledge` gets the ok tone. Renders nothing when
   * the document has neither.
   * @type {{ doc: any, sourceAsLink?: boolean, class?: string }}
   */
  let { doc, sourceAsLink = true, class: extra = "" } = $props();

  const source = $derived(String(doc?.source ?? "").trim());
  const tags = $derived(docTags(doc));
</script>

{#if source || tags.length > 0}
  <div class="doc-source-tags {extra}">
    {#if source}
      {#if sourceAsLink && isHttpUrl(source)}
        <a
          class="doc-source is-link"
          href={source}
          target="_blank"
          rel="noreferrer"
          title={source}
        >
          <span aria-hidden="true">↗</span>
          <span class="truncate">{source}</span>
        </a>
      {:else}
        <span class="doc-source truncate" title={source}>{source}</span>
      {/if}
    {/if}
    {#each tags as tag (tag)}
      {#if tag === "knowledge"}
        <Tag text="Knowledge" tone="ok" strong />
      {:else}
        <Tag text={tag} />
      {/if}
    {/each}
  </div>
{/if}

<style>
  .doc-source-tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-4) var(--space-6);
    min-width: 0;
  }
  .doc-source {
    display: inline-flex;
    align-items: center;
    gap: var(--space-4);
    min-width: 0;
    max-width: 20rem;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
  }
  .doc-source.is-link {
    color: var(--text-secondary);
  }
  .doc-source.is-link:hover {
    color: var(--accent-text);
  }
</style>
