<script>
  import { mutationOutbox, retryMutation } from "$lib/mutationOutbox.js";
  import {
    discardLegacyInboxWork,
    legacyInboxWork,
    retryLegacyInboxSend,
  } from "$lib/legacyInboxRecovery.js";
  import {
    OLDER_TAB_HELP,
    isOlderTabRow,
    olderTabKeys,
  } from "$lib/outboxOperations.js";
  import { policyEditConflict } from "$lib/askPolicySend.js";
  import { needsRulingReview } from "$lib/rulingConfirmation.js";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";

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
   * Work that goes out within a moment never needs this chip, so it appears
   * only once something has waited a little while, and the page does not
   * jump on every save.
   */
  const SETTLE_MS = 2_000;
  let count = $derived($mutationOutbox.length + $legacyInboxWork.length);
  /** Something needs the reader now: no waiting. */
  let urgent = $derived(
    $mutationOutbox.some((entry) => entry.state === "attention") ||
      $legacyInboxWork.length > 0,
  );
  let legacyNote = $state(/** @type {Record<string, string>} */ ({}));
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
   * Saved work that needs the reader. Many at once (an older tab, an outage)
   * must not mean one click per row.
   */
  let attention = $derived(
    $mutationOutbox.filter(
      (entry) =>
        entry.state === "attention" &&
        !policyEditConflict(entry) &&
        !needsRulingReview(entry),
    ),
  );
  let legacyRetryable = $derived(
    $legacyInboxWork.filter((entry) => entry.kind === "inbox-send"),
  );
  let retryingAll = $state(false);
  async function retryAll() {
    retryingAll = true;
    try {
      for (const entry of attention)
        await retryMutation(entry.key, { asNew: !!entry.failure?.expired });
      for (const entry of legacyRetryable)
        await retryLegacyInboxSend(entry.key, {
          asNew: !!entry.expired || !!entry.failure?.expired,
        }).catch(() => {});
    } finally {
      retryingAll = false;
    }
  }
  async function copyLegacy(entry) {
    try {
      await navigator.clipboard.writeText(entry.text);
      legacyNote = { ...legacyNote, [entry.key]: "" };
    } catch {
      legacyNote = {
        ...legacyNote,
        [entry.key]: "Select and copy the saved text above.",
      };
    }
  }
  async function retryLegacy(entry) {
    try {
      await retryLegacyInboxSend(entry.key, {
        asNew: !!entry.expired || !!entry.failure?.expired,
      });
      legacyNote = { ...legacyNote, [entry.key]: "" };
    } catch {
      /* Failure details are persisted on the record and shown inline. */
    }
  }
  async function discardLegacy(entry) {
    try {
      await discardLegacyInboxWork(entry);
      legacyNote = { ...legacyNote, [entry.key]: "" };
    } catch {
      legacyNote = {
        ...legacyNote,
        [entry.key]: "Couldn’t discard on this device. Try again.",
      };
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
        {#if attention.length + legacyRetryable.length > 1}
          <div class="unsent-bulk">
            <span>{attention.length + legacyRetryable.length} need you</span>
            <button
              type="button"
              class="unsent-btn"
              disabled={retryingAll}
              onclick={retryAll}
              data-unsent-retry-all>Retry all</button
            >
          </div>
        {/if}
        {#each $mutationOutbox as entry (entry.key)}
          <div class="unsent-item">
            <a class="unsent-title" href={entry.href}>{entry.title}</a>
            <MutationSendStatus {entry} />
          </div>
        {/each}
        {#each $legacyInboxWork as entry (`${entry.kind}:${entry.key}`)}
          <div class="unsent-item" data-legacy-inbox-work={entry.kind}>
            {#if entry.href}
              <a class="unsent-title" href={entry.href}>{entry.title}</a>
            {:else}
              <p class="unsent-title">{entry.title}</p>
            {/if}
            <div
              class="mb-2 rounded-md border border-edge bg-surface p-3 text-meta"
              role="status"
            >
              <p class="font-medium text-primary">
                {entry.kind === "inbox-send"
                  ? "Saved before this update"
                  : "Draft saved before this update"}
              </p>
              <p class="mt-1 text-secondary">
                {entry.failure?.message ||
                  (entry.kind === "inbox-send"
                    ? "Retry to send with its original key, or copy it and open Inbox."
                    : "Copy your saved text and open the thread in Inbox.")}
              </p>
              {#if entry.text}
                <textarea
                  class="mt-2 w-full rounded border border-edge bg-sunken p-2 text-primary"
                  aria-label="Saved Inbox text"
                  readonly
                  value={entry.text}
                ></textarea>
              {/if}
              <div class="mt-2 flex flex-wrap gap-2">
                {#if entry.text}
                  <button
                    type="button"
                    class="rounded border border-edge px-2 py-1 text-primary"
                    onclick={() => copyLegacy(entry)}>Copy text</button
                  >
                {/if}
                {#if entry.kind === "inbox-send"}
                  <button
                    type="button"
                    class="rounded border border-edge px-2 py-1 text-primary"
                    disabled={entry.state === "sending"}
                    onclick={() => retryLegacy(entry)}
                    >{entry.expired || entry.failure?.expired
                      ? "Retry as new"
                      : "Retry send"}</button
                  >
                {/if}
                {#if entry.href}
                  <a
                    class="rounded border border-edge px-2 py-1 text-primary"
                    href={entry.href}>Open in Inbox</a
                  >
                {/if}
                <button
                  type="button"
                  class="rounded border border-edge px-2 py-1 text-secondary"
                  onclick={() => discardLegacy(entry)}>Discard</button
                >
              </div>
              {#if legacyNote[entry.key]}
                <p class="mt-1 text-danger">{legacyNote[entry.key]}</p>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </details>
{/if}
