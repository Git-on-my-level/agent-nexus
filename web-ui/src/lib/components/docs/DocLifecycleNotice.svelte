<script>
  import ActorLabel from "$lib/components/ActorLabel.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * Trashed (danger) or archived (warn) notice above a document, with the
   * one action that undoes it.
   * @type {{ document: any, busy?: boolean, actorName: (id: string) => string, onRestore: () => void, onUnarchive: () => void }}
   */
  let { document, busy = false, actorName, onRestore, onUnarchive } = $props();
</script>

{#if document.trashed_at}
  <Callout tone="danger">
    <p class="font-semibold">This document is in trash</p>
    {#if document.trash_reason}
      <p class="mt-1 [overflow-wrap:anywhere]">
        Reason: {document.trash_reason}
      </p>
    {/if}
    <p class="mt-1 flex flex-wrap items-center gap-x-1 text-xs text-secondary">
      <span>Trashed</span>
      {#if document.trashed_by}
        <ActorLabel
          label={actorName(document.trashed_by)}
          seed={document.trashed_by}
          size="xs"
          prefix="by"
          nameClass="text-xs text-secondary"
        />
      {/if}
      <!-- No "at": a recent instant reads "3 h ago". -->
      <Time value={document.trashed_at} />
    </p>
    {#snippet actions()}
      <button
        class="ui-btn-secondary"
        type="button"
        disabled={busy}
        onclick={onRestore}>{busy ? "…" : "Restore"}</button
      >
    {/snippet}
  </Callout>
{:else if document.archived_at}
  <Callout tone="warn" icon="archive">
    <p class="flex min-w-0 flex-wrap items-center gap-x-1">
      <!-- No "on": a recent instant reads "3 h ago". -->
      <span>
        This document was archived <Time
          value={document.archived_at}
          fallback="—"
        />
      </span>
      {#if document.archived_by}
        <ActorLabel
          label={actorName(document.archived_by)}
          seed={document.archived_by}
          size="xs"
          prefix="by"
          nameClass="text-sm"
        />
      {/if}
      <span>.</span>
    </p>
    {#snippet actions()}
      <button
        class="ui-btn-secondary"
        type="button"
        disabled={busy}
        onclick={onUnarchive}>{busy ? "…" : "Unarchive"}</button
      >
    {/snippet}
  </Callout>
{/if}
