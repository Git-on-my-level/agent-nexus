<script>
  import {
    mutationOutbox,
    mutationConfirmations,
    discardMutation,
    editMutation,
    retryMutation,
  } from "$lib/mutationOutbox.js";
  import { SKIP, SKIP_MANY } from "$lib/standingRulingSend.js";
  import {
    OLDER_TAB_HELP,
    isOlderTabRow,
    olderTabKeys,
  } from "$lib/outboxOperations.js";
  import { policyEditConflict } from "$lib/askPolicySend.js";
  import { needsRulingReview } from "$lib/rulingConfirmation.js";
  import Time from "$lib/time/Time.svelte";
  import { attachmentFile } from "$lib/attachmentWork.js";
  let { target = "", entry: provided = null } = $props();
  let entry = $derived(
    provided ||
      $mutationOutbox.find((row) => row.target === target) ||
      $mutationConfirmations[target],
  );
  let localError = $state("");
  /*
   * A skip carries no text the reader wrote: no saved message to copy or
   * edit. It is sent again, or the decisions go back to Decide.
   */
  let isSkip = $derived(
    entry?.operation === SKIP || entry?.operation === SKIP_MANY,
  );
  async function keepInDecide() {
    try {
      await discardMutation(entry.key);
      localError = "";
    } catch {
      localError = "Couldn’t discard on this device. Try again.";
    }
  }
  /** An older open tab, which lacked this operation, gave up on it. */
  let olderTab = $derived(isOlderTabRow(entry, $olderTabKeys));
  function download() {
    const url = URL.createObjectURL(attachmentFile(entry.request));
    const link = document.createElement("a");
    link.href = url;
    link.download = entry.request.file.name;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(entry.text);
      localError = "";
    } catch {
      localError = "Select and copy the saved text above.";
    }
  }
  async function edit() {
    try {
      await editMutation(entry.key);
      localError = "";
    } catch {
      localError = "Your text is still here. Copy it before closing this tab.";
    }
  }
</script>

{#if entry}
  <div
    class="mb-2 rounded-md border border-line bg-panel p-3 text-meta"
    data-mutation-state={entry.state}
    role="status"
  >
    <p class="font-medium text-fg">
      {entry.state === "sent"
        ? "Sent"
        : entry.state === "attention"
          ? "Needs your attention"
          : entry.state === "retrying"
            ? "Retrying"
            : "Pending"}
    </p>
    {#if entry.operation === "inbox.controls"}
      <p class="mt-1 text-fg-muted">
        {entry.receipt?.controls?.length || 0} of {entry.request.items.length} actions
        confirmed.
      </p>
    {/if}
    {#if entry.operation === "events.lifecycle"}
      <p class="mt-1 text-fg-muted">
        {entry.receipt?.events?.length || 0} of {entry.request.items.length} events
        confirmed.
      </p>
    {/if}
    {#if entry.operation === "docs.lifecycle"}
      <p class="mt-1 text-fg-muted">
        {entry.receipt?.documents?.length || 0} of {entry.request.items.length} documents
        confirmed.
      </p>
    {/if}
    {#if policyEditConflict(entry)}
      <p class="mt-1 text-fg-muted">
        Preferences changed before this request could be saved.
      </p>
      <a class="ui-prose-link" href={entry.href}>Review the latest</a>
    {:else if needsRulingReview(entry)}
      {@const current = entry.failure?.rulingReview}
      <p class="mt-1 text-fg-muted">
        {entry.failure?.status === 409
          ? "Review the current ruling before confirming again."
          : entry.failure?.message}
      </p>
      {#if current}
        <p class="mt-2 text-fg">
          {current.title} · <span class="capitalize">{current.status}</span>
          {#if current.mode}
            · {current.mode}{/if}
          {#if current.supersededBy}
            · replaced by {current.supersededBy}{/if}
        </p>
        <p class="mt-1 whitespace-pre-wrap break-words text-fg-muted">
          {current.body}
        </p>
      {:else if entry.text}
        <p class="mt-2 text-fg">{entry.text}</p>
      {/if}
      <div class="mt-2 flex flex-wrap items-center gap-2">
        <a class="ui-prose-link" href={entry.href} data-sveltekit-reload
          >Review latest ruling</a
        >
        <button type="button" class="ui-btn-secondary" onclick={keepInDecide}
          >Discard saved confirmation</button
        >
      </div>
      {#if localError}<p class="mt-1 text-danger-text" role="alert">
          {localError}
        </p>{/if}
    {:else if entry.state !== "sent" && isSkip}
      <p class="mt-1 text-fg-muted">
        {olderTab
          ? OLDER_TAB_HELP
          : entry.state === "attention"
            ? entry.failure?.message || "This skip did not go through."
            : "Saved on this device. Waiting for confirmation."}
      </p>
      {#if entry.state === "attention"}
        <div class="mt-2 flex gap-2">
          <button
            type="button"
            class="rounded border border-line px-2 py-1 text-fg"
            onclick={() =>
              retryMutation(entry.key, { asNew: !!entry.failure?.expired })}
            >Retry skip</button
          >
          <button
            type="button"
            class="rounded border border-line px-2 py-1 text-fg"
            onclick={keepInDecide}
            title="Keep these decisions in Decide">Don't skip</button
          >
        </div>
        {#if localError}<p class="mt-1 text-danger-text" role="alert">
            {localError}
          </p>{/if}
      {/if}
    {:else if entry.state !== "sent"}
      <p class="mt-1 text-fg-muted">
        {olderTab
          ? OLDER_TAB_HELP
          : entry.failure?.message ||
            "Saved on this device. Waiting for confirmation."}
      </p>
      {#if entry.state === "retrying"}<p class="mt-1 text-fg-muted">
          Next attempt: <Time value={entry.nextAt} style="clock" />
        </p>{/if}
      <textarea
        class="mt-2 w-full rounded border border-line bg-bg-soft p-2 text-fg"
        aria-label="Saved message"
        readonly
        value={entry.text}
      ></textarea>
      <div class="mt-2 flex gap-2">
        {#if entry.operation === "artifacts.attachments.create"}
          <button
            type="button"
            class="rounded border border-line px-2 py-1 text-fg"
            onclick={download}>Save file</button
          >
        {/if}
        <button
          type="button"
          class="rounded border border-line px-2 py-1 text-fg"
          onclick={copy}>Copy text</button
        >
        {#if entry.state === "attention"}
          {#if (entry.operation !== "docs.lifecycle" || entry.receipt?.documents?.length !== entry.request.items.length) && (entry.operation !== "events.lifecycle" || entry.receipt?.events?.length !== entry.request.items.length)}
            <button
              type="button"
              class="rounded border border-line px-2 py-1 text-fg"
              onclick={edit}
              >{entry.operation === "artifacts.attachments.create"
                ? "Choose replacement"
                : ["cards.move"].includes(entry.operation)
                  ? "Edit move"
                  : entry.operation === "cards.patch"
                    ? "Edit assignment"
                    : [
                          "docs.lifecycle",
                          "events.lifecycle",
                          "inbox.controls",
                        ].includes(entry.operation)
                      ? "Edit request"
                      : entry.operation === "topics.patch"
                        ? "Edit project"
                        : entry.operation.startsWith("work.") &&
                            entry.operation !== "work.create"
                          ? "Edit grouping"
                          : "Edit message"}</button
            >
          {/if}
        {/if}
        {#if entry.state === "attention" || (entry.operation === "inbox.controls" && entry.state === "retrying")}
          <button
            type="button"
            class="rounded border border-line px-2 py-1 text-fg"
            onclick={() =>
              retryMutation(entry.key, { asNew: !!entry.failure?.expired })}
            >{entry.failure?.expired
              ? "Retry as new"
              : entry.state === "retrying"
                ? "Retry confirmation"
                : "Retry send"}</button
          >
        {/if}
      </div>
      {#if localError}<p class="mt-1 text-danger-text">{localError}</p>{/if}
      {#if entry.failure?.detail}<details class="mt-2 text-micro text-fg-muted">
          <summary>Technical details</summary>
          <pre class="mt-2 whitespace-pre-wrap break-words">{entry.failure
              .detail}</pre>
        </details>{/if}
    {/if}
  </div>
{/if}
