<script>
  import {
    inboxResponseToast,
    inboxUnsentResponses,
  } from "$lib/inboxResponseQueue.js";
  import { mutationOutbox, retryMutation } from "$lib/mutationOutbox.js";
  import {
    OLDER_TAB_HELP,
    isOlderTabRow,
    olderTabKeys,
  } from "$lib/outboxOperations.js";
  import { policyEditConflict } from "$lib/askPolicySend.js";
  import { needsRulingReview } from "$lib/rulingConfirmation.js";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import InboxSendStatus from "./InboxSendStatus.svelte";
  import { workspacePath } from "$lib/workspacePaths.js";

  /**
   * `collapsed`: the rail is an icon column, so only the glyph shows.
   * `floating`: a small pill above the phone bottom bar, for widths where
   * the rail is hidden; the list then opens upward from it.
   * @type {{ collapsed?: boolean, floating?: boolean }}
   */
  let { collapsed = false, floating = false } = $props();

  let open = $state(false);
  let details = $state(null);
  let popStyle = $state("");

  /** Float the list beside the trigger, kept inside the viewport. */
  function place() {
    const trigger = details?.querySelector("summary");
    if (!details?.open || !trigger) return;
    const r = trigger.getBoundingClientRect();
    const width = Math.min(360, window.innerWidth - 16);
    const left = Math.max(
      8,
      Math.min(floating ? r.left : r.right + 8, window.innerWidth - width - 8),
    );
    const bottom = Math.max(
      8,
      window.innerHeight - (floating ? r.top - 6 : r.bottom),
    );
    popStyle = `left:${left}px;bottom:${bottom}px;width:${width}px`;
  }

  /*
   * An answer still inside its undo window is already on screen in the undo
   * toast; listing it here too says the same thing twice. Everything else
   * that goes out within a moment (a move, a PM answer) never needs this
   * chip, so it appears only once something has waited a little while, and
   * the page does not jump on every answer.
   */
  const SETTLE_MS = 2_000;
  let responses = $derived(
    $inboxUnsentResponses.filter(
      (entry) =>
        !(
          $inboxResponseToast?.state === "pending" &&
          $inboxResponseToast.itemId === entry.itemId
        ),
    ),
  );
  let count = $derived(responses.length + $mutationOutbox.length);
  /** Something needs the reader now: no waiting. */
  let urgent = $derived(
    responses.some((entry) => entry.state === "attention") ||
      $mutationOutbox.some((entry) => entry.state === "attention"),
  );
  let settled = $state(false);
  $effect(() => {
    if (!count) {
      settled = false;
      open = false;
      return;
    }
    if (settled) return;
    const timer = setTimeout(() => (settled = true), SETTLE_MS);
    return () => clearTimeout(timer);
  });

  /*
   * Saved work that needs the reader. Many at once (a bulk skip an older tab
   * stranded, an outage) must not mean one click per row.
   */
  let attention = $derived(
    $mutationOutbox.filter(
      (entry) =>
        entry.state === "attention" &&
        !policyEditConflict(entry) &&
        !needsRulingReview(entry),
    ),
  );
  let retryingAll = $state(false);
  async function retryAll() {
    retryingAll = true;
    try {
      for (const entry of attention)
        await retryMutation(entry.key, { asNew: !!entry.failure?.expired });
    } finally {
      retryingAll = false;
    }
  }

  /** A saved response belongs to the workspace it was written in. */
  function decideHref(entry) {
    const path = `/inbox/${encodeURIComponent(entry.itemId)}`;
    try {
      const [organization, workspace] = JSON.parse(entry.identity);
      return workspacePath(organization, workspace, path);
    } catch {
      return path;
    }
  }
</script>

{#if count && (settled || urgent)}
  <!--
    A rail-footer item, never in the page flow: an empty band across the
    app is worse than a quiet line where the account lives. The list floats
    beside the rail (position: fixed) so a narrow or collapsed rail never
    clips it.
  -->
  <details
    class="unsent"
    class:is-collapsed={collapsed}
    class:is-floating={floating}
    bind:open
    bind:this={details}
    ontoggle={place}
    data-unsent-indicator
  >
    <summary
      class="rail-item unsent-trigger"
      title={collapsed ? `${count} unsent` : undefined}
    >
      <Icon name="alert" />
      <span class="rail-item-label">{count} unsent</span>
    </summary>
    {#if open}
      <div class="unsent-pop" style={popStyle} data-unsent-list>
        <p class="unsent-pop-head">Saved on this device, not yet confirmed</p>
        {#if $mutationOutbox.some( (entry) => isOlderTabRow(entry, $olderTabKeys), )}
          <p class="unsent-sub is-warn" role="status" data-older-tab>
            {OLDER_TAB_HELP}
          </p>
        {/if}
        {#if attention.length > 1}
          <div class="unsent-bulk">
            <span>{attention.length} need you</span>
            <button
              type="button"
              class="unsent-btn"
              disabled={retryingAll}
              onclick={retryAll}
              data-unsent-retry-all>Retry all</button
            >
          </div>
        {/if}
        {#each responses as entry (entry.request.idempotency_key)}
          <div class="unsent-item">
            <a class="unsent-title" href={decideHref(entry)}
              >{entry.item?.title || "Open saved response"}</a
            >
            <InboxSendStatus itemId={entry.itemId} />
          </div>
        {/each}
        {#each $mutationOutbox as entry (entry.key)}
          <div class="unsent-item">
            <a class="unsent-title" href={entry.href}>{entry.title}</a>
            <MutationSendStatus {entry} />
          </div>
        {/each}
      </div>
    {/if}
  </details>
{/if}
