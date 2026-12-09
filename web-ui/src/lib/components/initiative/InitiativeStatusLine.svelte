<script>
  import Dot from "$lib/components/page/Dot.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import InitiativeProgress from "$lib/components/watch/InitiativeProgress.svelte";
  import { WATCH_STATE_LABELS } from "$lib/brief.js";
  import { deadlineCue } from "$lib/inboxThreadModel.js";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";

  /**
   * The line under an initiative's title, in the Inbox header's grammar:
   * `◷ due Sat 10:55 · ● Moving · next: … · promise …`. State and its reason
   * come from the brief, the one computed read; nothing here is stored or
   * hand-written. The progress bar follows on its own line.
   *
   * @type {{ briefRow: any, briefParts: Array<{ field: string, text: string }>, briefPending: boolean, partial: boolean, dueAt?: string, title: string, now: number }}
   */
  let {
    briefRow,
    briefParts,
    briefPending,
    partial,
    dueAt = "",
    title,
    now,
  } = $props();

  const DOTS = { past_promise: "warn", done: "accent", moving: "live" };
  let due = $derived(
    briefRow?.state === "done" ? null : deadlineCue(dueAt, now),
  );
</script>

<p class="initiative-status" data-initiative-status>
  {#if due}
    <span
      class="initiative-due"
      class:is-danger={due.tone === "danger"}
      class:is-warn={due.tone === "warn"}
      title={formatAbsoluteDateTime(dueAt)}
      ><Icon name="clock" />{due.text}</span
    >
  {/if}
  {#if briefRow}
    {#if due}<span class="sep" aria-hidden="true">·</span>{/if}
    <span class="initiative-state">
      <Dot tone={DOTS[briefRow.state] ?? ""} />
      <span data-source="computed:initiatives.state"
        >{WATCH_STATE_LABELS[briefRow.state]}</span
      >
    </span>
    {#each briefParts as part (part.field)}
      <span class="sep" aria-hidden="true">·</span><span
        class:is-warn={part.field === "initiatives.past_promise_for"}
        data-source={`computed:${part.field}`}>{part.text}</span
      >
    {/each}
  {:else if briefPending}
    <span class="text-tertiary" role="status">Reading state…</span>
  {/if}
  {#if partial}
    <!-- The list's own row is on screen while the card is read. Say so
         rather than letting a partial view pass for the whole. -->
    <span class="text-tertiary" role="status">Reading the initiative…</span>
  {/if}
</p>
{#if briefRow?.progress}
  <div class="mt-2 w-full max-w-sm sm:w-56" data-initiative-progress>
    <InitiativeProgress
      progress={briefRow.progress}
      state={briefRow.state}
      {title}
      variant="card"
    />
  </div>
{/if}

<style>
  .initiative-status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-4) var(--space-8);
    font-size: var(--text-sm);
    color: var(--text-secondary);
  }
  .initiative-status :global(.icon) {
    width: var(--icon-sm);
    height: var(--icon-sm);
  }
  .initiative-due,
  .initiative-state {
    display: inline-flex;
    align-items: center;
    gap: var(--space-6);
  }
  .initiative-due {
    gap: var(--space-4);
  }
  .initiative-state {
    color: var(--text-primary);
  }
  .is-warn {
    color: var(--status-warn);
  }
  .is-danger {
    color: var(--status-danger);
  }
  .sep {
    color: var(--text-tertiary);
  }
</style>
