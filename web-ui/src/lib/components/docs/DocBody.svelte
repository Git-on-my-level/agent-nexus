<script>
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import VisualReport from "$lib/components/reports/VisualReport.svelte";
  import Callout from "$lib/components/page/Callout.svelte";

  /**
   * The rendered document: Inbox reading typography (15px/1.55 at the
   * reading measure, serif H1, quiet H2) for Markdown, full width for a
   * visual report, whose source stays one disclosure away. `root` is bound
   * to the body element so selection comments, highlights and the outline
   * can read it.
   * @type {{
   *   content: string,
   *   visualReport: { recognized: boolean, report?: any, errors?: string[] },
   *   documentId: string,
   *   documentTitle: string,
   *   revisionRef?: string,
   *   root?: HTMLElement | null,
   *   onmouseup?: () => void,
   * }}
   */
  let {
    content,
    visualReport,
    documentId,
    documentTitle,
    revisionRef = "",
    root = $bindable(null),
    onmouseup,
  } = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  bind:this={root}
  class="js-doc-markdown-body doc-body"
  class:is-report={visualReport.recognized}
  role="region"
  aria-label="Document body"
  {onmouseup}
>
  {#if visualReport.recognized}
    {#if visualReport.report}
      <!-- The page prints the document's title above; a report of the same
           name does not print it again. -->
      <VisualReport
        report={visualReport.report}
        {documentId}
        {documentTitle}
        {revisionRef}
      />
    {:else}
      <Callout tone="warn">
        <p class="font-medium">Report cannot be rendered</p>
        <p class="mt-1 text-secondary">
          This document has an invalid or unsupported visual report. Its source
          remains available below.
        </p>
        <ul class="mt-1 list-inside list-disc text-xs text-secondary">
          {#each visualReport.errors ?? [] as error}<li>{error}</li>{/each}
        </ul>
      </Callout>
    {/if}
    <details class="doc-report-source" data-export-omit>
      <summary>View report source</summary>
      <pre>{content}</pre>
    </details>
  {:else if content}
    <MarkdownRenderer source={content} class="markdown-rendered--doc" />
  {:else}
    <p class="text-sm text-tertiary">(No content)</p>
  {/if}
</div>

<style>
  .doc-body {
    min-width: 0;
    max-width: var(--measure);
  }
  .doc-body.is-report {
    width: 100%;
    max-width: none;
  }
  .doc-body :global(.markdown-rendered--doc) {
    font-size: var(--text-body);
    line-height: var(--leading-prose);
    color: var(--text-primary);
  }
  .doc-body :global(.markdown-rendered--doc h1) {
    font-family: var(--font-serif);
    font-size: var(--text-2xl);
    font-weight: var(--weight-medium);
    letter-spacing: var(--tracking-tight);
    line-height: var(--leading-tight);
  }
  .doc-body :global(.markdown-rendered--doc h2) {
    font-size: var(--text-lg);
    font-weight: var(--weight-semibold);
    padding-bottom: 0;
    border-bottom: 0;
  }
  .doc-body :global(.markdown-rendered--doc h3) {
    font-size: var(--text-body);
    font-weight: var(--weight-semibold);
  }
  /* The source is code: a quiet sunken block, one disclosure away. */
  .doc-report-source {
    margin-top: var(--space-20);
    padding: var(--space-12);
    border-radius: var(--radius-md);
    background: var(--bg-sunken);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
  }
  .doc-report-source summary {
    cursor: pointer;
    width: fit-content;
  }
  .doc-report-source summary:hover {
    color: var(--text-primary);
  }
  .doc-report-source pre {
    margin-top: var(--space-8);
    max-height: 24rem;
    overflow: auto;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-family: var(--font-mono);
    color: var(--text-secondary);
  }
</style>
