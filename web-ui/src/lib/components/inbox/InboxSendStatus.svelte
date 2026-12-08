<script>
  import Time from "$lib/time/Time.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    inboxUnsentResponses,
    inboxResponseFailures,
    inboxResponseOverlay,
    retryInboxResponse,
    editInboxResponse,
    discardInboxResponse,
  } from "$lib/inboxResponseQueue.js";

  /**
   * One saved Inbox response in the unsent popover: state, the saved text,
   * then Edit (primary), Copy, and an overflow with Retry and Discard.
   *
   * Discard is an explicit reader decision with Copy offered first, so it
   * is allowed for an expired or uncertain request too (see
   * docs/durable-user-work.md). It confirms inline, says the reply may
   * already have been delivered, and goes through the existing
   * `discardInboxResponse` path.
   */
  let { itemId } = $props();
  let record = $derived(
    $inboxUnsentResponses.find((entry) => entry.itemId === itemId),
  );
  let failure = $derived($inboxResponseFailures[itemId] || record?.failure);
  let confirmed = $derived(
    $inboxResponseOverlay[itemId]?.status === "committed",
  );
  let state = $derived(
    confirmed ? "sent" : failure?.state || record?.state || "",
  );
  let text = $derived(
    record?.request.response_text || failure?.response_text || "",
  );
  // Missing projections and other errors retain retry/edit actions.
  let gone = $derived(failure?.closed === true);
  let copied = $state(false);
  let copyError = $state("");
  let more = $state(false);
  let confirming = $state(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
      copyError = "";
      return true;
    } catch {
      copyError = "Select and copy the saved text below.";
      return false;
    }
  }

  async function copyAndDiscard() {
    if (!(await copy())) return;
    discardInboxResponse(itemId);
  }

  const STATE_LABEL = {
    sent: "Sent",
    attention: "Needs your attention",
    retrying: "Retrying",
    sending: "Sending…",
  };
</script>

{#if record || failure || confirmed}
  <div
    class="unsent-status"
    role="status"
    data-inbox-send-state={state}
    data-inbox-response-error={failure ? "" : undefined}
  >
    <p class="unsent-state">
      <span class="unsent-state-label" class:is-warn={state === "attention"}
        >{STATE_LABEL[state] ?? "Pending"}</span
      >
      {#if state !== "sent"}
        · {failure?.error ||
          "Kept on this device until the service confirms it."}
      {/if}
    </p>
    {#if failure?.nextAt}
      <p class="unsent-sub">
        Next attempt <Time value={failure.nextAt} style="clock" />
      </p>
    {/if}
    {#if failure || state === "attention"}
      <textarea
        class="unsent-text"
        aria-label="Saved response"
        value={text}
        readonly
        rows="3"
      ></textarea>
      {#if confirming}
        <div class="unsent-confirm" role="group" aria-label="Discard">
          <p>Discard this saved reply? It may already have been delivered.</p>
          <div class="unsent-actions">
            <button
              type="button"
              class="unsent-btn is-danger"
              data-inbox-discard
              onclick={() => void copyAndDiscard()}>Copy & discard</button
            >
            <button
              type="button"
              class="unsent-btn"
              onclick={() => (confirming = false)}>Cancel</button
            >
          </div>
        </div>
      {:else}
        <div class="unsent-actions">
          {#if gone}
            <button
              type="button"
              class="unsent-btn is-primary"
              onclick={() => (confirming = true)}>Discard…</button
            >
            <button type="button" class="unsent-btn" onclick={copy}
              >{copied ? "Copied" : "Copy text"}</button
            >
          {:else}
            <button
              type="button"
              class="unsent-btn is-primary"
              onclick={() => editInboxResponse(itemId)}>Edit response</button
            >
            <button type="button" class="unsent-btn" onclick={copy}
              >{copied ? "Copied" : "Copy text"}</button
            >
            <span class="unsent-more">
              <button
                type="button"
                class="unsent-btn is-icon"
                aria-label="More actions"
                aria-expanded={more}
                onclick={() => (more = !more)}><Icon name="more" /></button
              >
              {#if more}
                <span class="unsent-more-menu" role="menu">
                  <button
                    type="button"
                    role="menuitem"
                    onclick={() => {
                      more = false;
                      void retryInboxResponse(itemId, {
                        asNew: !!failure?.expired,
                      });
                    }}
                    >{failure?.expired ? "Retry as new" : "Retry send"}</button
                  >
                  {#if failure}
                    <button
                      type="button"
                      role="menuitem"
                      class="is-danger"
                      onclick={() => {
                        more = false;
                        confirming = true;
                      }}>Discard…</button
                    >
                  {/if}
                </span>
              {/if}
            </span>
          {/if}
        </div>
      {/if}
      {#if copyError}<p class="unsent-sub">{copyError}</p>{/if}
      {#if failure?.detail}
        <details class="unsent-details">
          <summary>Technical details</summary>
          <pre>{failure.detail}</pre>
        </details>
      {/if}
    {/if}
  </div>
{/if}
