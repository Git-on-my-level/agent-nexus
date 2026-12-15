<script>
  import StateError from "$lib/components/state/StateError.svelte";
  import ActorLabel from "$lib/components/ActorLabel.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * Version history as a quiet timeline: a dot per version (accent for the
   * current one), the version's age, author and short hash. Clicking a
   * version shows it in the reader.
   * @type {{
   *   revisions: any[],
   *   headId?: string,
   *   selectedId?: string,
   *   loading?: boolean,
   *   error?: string,
   *   onretry?: () => void,
   *   actorName: (id: string) => string,
   *   onSelect: (rev: any) => void,
   * }}
   */
  let {
    revisions,
    headId = "",
    selectedId = "",
    loading = false,
    error = "",
    onretry,
    actorName,
    onSelect,
  } = $props();
</script>

{#if loading}
  <p class="doc-rev-note" role="status">Loading revision history...</p>
{:else if error}
  <StateError title="Version history didn’t load" message={error} {onretry} />
{:else if revisions.length === 0}
  <p class="doc-rev-note">No earlier revisions found.</p>
{:else}
  <ol class="doc-revs">
    {#each revisions as rev, i (rev.revision_id ?? i)}
      {@const isHead = rev.revision_id === headId}
      <li>
        <button
          class="doc-rev"
          class:is-selected={selectedId === rev.revision_id}
          onclick={() => onSelect(rev)}
          type="button"
        >
          <span
            class="doc-rev-dot"
            class:is-head={isHead}
            class:has-tail={i < revisions.length - 1}
            aria-hidden="true"
          ></span>
          <span class="min-w-0 flex-1">
            <span class="doc-rev-title"
              >{#if isHead}Current version{:else}Version {rev.revision_number}{/if}</span
            >
            <span class="doc-rev-meta">
              <Time value={rev.created_at} />
              <span aria-hidden="true">·</span>
              <ActorLabel
                label={actorName(rev.created_by)}
                seed={rev.created_by}
                size="xs"
                nameClass="text-xs text-tertiary"
              />
            </span>
            {#if rev.revision_hash}
              <span class="doc-rev-hash">{rev.revision_hash.slice(0, 12)}…</span
              >
            {/if}
          </span>
        </button>
      </li>
    {/each}
  </ol>
{/if}

<style>
  .doc-rev-note {
    padding: var(--space-12) var(--space-14);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
  }
  .doc-revs {
    margin: 0;
    padding: var(--space-4);
    list-style: none;
  }
  .doc-rev {
    display: flex;
    width: 100%;
    gap: var(--space-10);
    padding: var(--space-8) var(--space-10);
    border-radius: var(--radius-sm);
    text-align: left;
  }
  .doc-rev:hover {
    background: var(--bg-hover);
  }
  .doc-rev.is-selected {
    background: var(--bg-selected);
  }
  .doc-rev-dot {
    position: relative;
    flex: none;
    width: var(--dot);
    height: var(--dot);
    margin-top: 6px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--text-tertiary);
  }
  .doc-rev-dot.is-head {
    background: var(--accent);
    box-shadow: none;
  }
  .doc-rev-dot.has-tail::after {
    content: "";
    position: absolute;
    left: 3px;
    top: calc(var(--dot) + 4px);
    width: 1px;
    height: 34px;
    background: var(--border-subtle);
  }
  .doc-rev-title {
    display: block;
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    color: var(--text-primary);
  }
  .doc-rev-meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 var(--space-4);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
  }
  .doc-rev-hash {
    display: block;
    margin-top: 1px;
    font-family: var(--font-mono);
    font-size: var(--text-xs);
    color: var(--text-tertiary);
  }
</style>
