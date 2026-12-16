<script>
  import { tooltip } from "$lib/actions/tooltip.js";
  import Time from "$lib/time/Time.svelte";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import LeadingSelectionGlyph from "$lib/components/LeadingSelectionGlyph.svelte";
  import LifecycleBadge from "$lib/components/LifecycleBadge.svelte";
  import WorkspaceListRowShell from "$lib/components/WorkspaceListRowShell.svelte";
  import { BOARD_LIFECYCLE_STATE_LABELS } from "$lib/boardUtils";
  import { copyText } from "$lib/clipboard.js";
  import { resourceDisplayLabel } from "$lib/resourceIdentity.js";
  import DocSourceTags from "./DocSourceTags.svelte";
  import { commentRestatesTitle, previewText } from "./docText.js";

  /**
   * One Docs list row: title · lifecycle/version badges, one-line summary,
   * source and tags, and the last comment when it says something the title
   * does not. Unboxed and hairline-divided (WorkspaceListRowShell); in select
   * mode the whole row toggles selection instead of navigating.
   * @type {{
   *   doc: any,
   *   href: string,
   *   link: string,
   *   author?: { name: string, title?: string, pending?: boolean } | null,
   *   forceLifecycle?: boolean,
   *   selectMode?: boolean,
   *   selected?: boolean,
   *   onselectclick?: (event: MouseEvent) => void,
   *   onselectkeydown?: (event: KeyboardEvent) => void,
   * }}
   */
  let {
    doc,
    href,
    link,
    author = null,
    forceLifecycle = false,
    selectMode = false,
    selected = false,
    onselectclick,
    onselectkeydown,
  } = $props();

  const title = $derived(resourceDisplayLabel(doc));
  const summary = $derived(String(doc?.summary ?? "").trim());
  const commentBody = $derived(String(doc?.last_comment?.body ?? "").trim());
  const showComment = $derived(
    Boolean(commentBody) && !commentRestatesTitle(commentBody, title),
  );
</script>

{#snippet byline()}
  Updated <Time value={doc.updated_at} fallback="—" />
  {#if author && !author.pending}
    <!-- The name comes from data the row already carries; a name still
         loading is left out rather than shown as a raw id and corrected. -->
    <span class="whitespace-nowrap" title={author.title}>by {author.name}</span>
  {/if}
{/snippet}

{#snippet heading()}
  <div class="doc-row-title-line">
    <span class="doc-row-title" use:tooltip={{ text: title, ifClipped: true }}
      >{title}</span
    >
    <LifecycleBadge
      state={doc.state}
      label={BOARD_LIFECYCLE_STATE_LABELS[doc.state]}
      forceShow={forceLifecycle}
    />
    {#if doc.head_revision_number != null}
      <span class="doc-row-version" title="Latest version"
        >v{doc.head_revision_number}</span
      >
    {/if}
  </div>
  {#if summary}<p class="doc-row-summary">{summary}</p>{/if}
{/snippet}

{#snippet details(sourceAsLink)}
  <p class="doc-row-byline sm:hidden">{@render byline()}</p>
  <DocSourceTags {doc} {sourceAsLink} class="mt-1" />
  {#if showComment}
    <p class="doc-row-comment">
      <span class="shrink-0 text-tertiary">Last comment</span>
      <span class="min-w-0 truncate text-secondary" title={commentBody}>
        {previewText(commentBody)}
      </span>
      <span aria-hidden="true" class="shrink-0 text-tertiary">·</span>
      <span class="shrink-0 tabular-nums text-tertiary">
        <Time value={doc.last_comment.created_at} fallback="—" />
      </span>
    </p>
  {/if}
{/snippet}

{#if selectMode}
  <div
    aria-label={`${selected ? "Deselect" : "Select"} ${title}`}
    aria-pressed={selected}
    class="doc-row-select"
    class:is-selected={selected}
    onclick={onselectclick}
    onkeydown={onselectkeydown}
    role="button"
    tabindex="0"
  >
    <div class="flex shrink-0 items-center pl-3">
      <LeadingSelectionGlyph {selected} />
    </div>
    <div class="doc-row-main pointer-events-none">
      <div class="flex min-w-0 items-start justify-between gap-3">
        <div class="min-w-0 flex-1">
          {@render heading()}
          {@render details(false)}
        </div>
        <span class="doc-row-meta hidden sm:inline">{@render byline()}</span>
      </div>
    </div>
  </div>
{:else}
  <WorkspaceListRowShell
    contextMenuItems={[
      {
        key: "copy-link",
        label: "Copy link",
        onSelect: () => void copyText(link),
      },
    ]}
  >
    {#snippet row()}
      <div class="doc-row-main">
        <div class="flex min-w-0 items-start justify-between gap-2">
          <a class="doc-row-link" {href}>{@render heading()}</a>
          <div class="shrink-0 sm:hidden">
            <CopyButton
              value={link}
              iconOnly
              icon="link"
              label="Copy document link"
              size="sm"
            />
          </div>
        </div>
        {@render details(true)}
      </div>
    {/snippet}
    {#snippet meta()}
      <!-- Same words as the phone row: a bare "7 min ago" at the end of a
           row does not say which of a doc's several timestamps it is. -->
      <span class="hidden whitespace-nowrap text-right sm:inline"
        >{@render byline()}</span
      >
    {/snippet}
    {#snippet actions()}
      <div class="hidden sm:block">
        <CopyButton
          value={link}
          iconOnly
          icon="link"
          label="Copy document link"
          size="sm"
        />
      </div>
    {/snippet}
  </WorkspaceListRowShell>
{/if}

<style>
  .doc-row-main {
    min-width: 0;
    flex: 1 1 auto;
    padding: var(--space-10) var(--space-12);
  }
  .doc-row-link {
    display: block;
    min-width: 0;
    flex: 1 1 auto;
    color: inherit;
    text-decoration: none;
  }
  .doc-row-link:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: var(--radius-xs);
  }
  .doc-row-title-line {
    display: inline-flex;
    max-width: 100%;
    min-width: 0;
    align-items: center;
    gap: var(--space-8);
  }
  .doc-row-title {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-ui);
    font-weight: var(--weight-medium);
    color: var(--text-primary);
  }
  .doc-row-version {
    flex: none;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
  }
  .doc-row-summary {
    margin-top: 1px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-sm);
    color: var(--text-secondary);
  }
  .doc-row-byline,
  .doc-row-meta {
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
  }
  .doc-row-byline {
    margin-top: 2px;
  }
  .doc-row-meta {
    flex: none;
    padding-top: 1px;
    white-space: nowrap;
  }
  .doc-row-comment {
    display: flex;
    min-width: 0;
    align-items: baseline;
    gap: var(--space-6);
    margin-top: var(--space-4);
    font-size: var(--text-xs);
  }
  .doc-row-select {
    position: relative;
    display: flex;
    align-items: stretch;
    cursor: pointer;
    border-radius: var(--radius-sm);
    outline: none;
    transition: background-color var(--dur-1);
  }
  .doc-row-select::after {
    content: "";
    position: absolute;
    left: var(--space-12);
    right: var(--space-12);
    bottom: 0;
    border-bottom: 1px solid var(--border-subtle);
  }
  .doc-row-select:hover {
    background: var(--bg-hover);
  }
  .doc-row-select.is-selected {
    background: var(--bg-selected);
  }
  .doc-row-select:focus-visible {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .doc-row-link:hover .doc-row-title {
    color: var(--accent-text);
  }
</style>
