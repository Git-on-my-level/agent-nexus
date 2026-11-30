<script>
  /**
   * Standing rulings: the answers the reader made durable, and the kinds of
   * ask they sent back for good. Collapsed until opened; the list is read
   * only then. Revoking goes through the durable outbox.
   */
  import { tick } from "svelte";
  import { coreClient } from "$lib/coreClient";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import {
    mutationConfirmations,
    mutationOutbox,
  } from "$lib/mutationOutbox.js";
  import {
    STANDING_OPERATIONS,
    enqueueRulingRevoke,
    revokeTarget,
  } from "$lib/standingRulings.js";
  import { formatUtcDay } from "$lib/time/format.js";

  let { href = "" } = $props();

  let open = $state(false);
  let state = $state("idle"); // idle | loading | ready | failed
  let rulings = $state([]);
  let saveError = $state("");
  let cursor = $state("");
  let revision = $state("");
  let loadingMore = $state(false);
  let pageError = $state(false);

  async function load() {
    state = "loading";
    try {
      const result = await coreClient.rulingsList();
      rulings = result?.rulings ?? [];
      cursor = result?.next_cursor ?? "";
      revision = result?.source_revision ?? "";
      pageError = false;
      state = "ready";
    } catch {
      state = "failed";
    }
  }

  async function loadMore() {
    if (loadingMore || !cursor) return;
    loadingMore = true;
    pageError = false;
    try {
      const result = await coreClient.rulingsList({ after: cursor });
      if (result?.source_revision !== revision) {
        await load();
        return;
      }
      const already = new Set(rulings.map((ruling) => ruling.id));
      rulings = [
        ...rulings,
        ...(result?.rulings ?? []).filter((ruling) => !already.has(ruling.id)),
      ];
      cursor = result?.next_cursor ?? "";
    } catch {
      pageError = true;
    } finally {
      loadingMore = false;
    }
  }

  async function followCitation() {
    const fragment = window.location.hash.slice(1);
    if (!fragment.startsWith("revoke-")) return;
    open = true;
    if (state !== "ready") await load();
    for (
      let page = 0;
      page < 10 &&
      cursor &&
      !pageError &&
      !rulings.some((row) => `revoke-${row.id}` === fragment);
      page += 1
    ) {
      await loadMore();
    }
    await tick();
    document.getElementById(fragment)?.focus();
  }

  $effect(() => {
    void followCitation();
    window.addEventListener("hashchange", followCitation);
    return () => window.removeEventListener("hashchange", followCitation);
  });

  function toggle() {
    open = !open;
    if (open && state !== "loading" && !loadingMore) void load();
  }

  /** A ruling whose revoke is waiting, sending or confirmed is not listed. */
  let revoking = $derived(
    new Set([
      ...($mutationOutbox ?? [])
        .filter((entry) => entry.state !== "attention")
        .map((entry) => entry.target),
      ...Object.keys($mutationConfirmations ?? {}),
    ]),
  );
  let shown = $derived(
    rulings.filter(
      (ruling) =>
        ruling.active !== false && !revoking.has(revokeTarget(ruling.id)),
    ),
  );
  /** Rulings and send-backs that did not go through and need the reader. */
  let stuck = $derived(
    ($mutationOutbox ?? []).filter(
      (entry) =>
        STANDING_OPERATIONS.includes(entry.operation) &&
        entry.state === "attention",
    ),
  );

  async function revoke(ruling) {
    saveError = "";
    try {
      await enqueueRulingRevoke({
        id: ruling.id,
        question: ruling.question,
        href,
      });
    } catch {
      saveError =
        "Couldn’t save this on this device, so the ruling was not revoked.";
    }
  }

  const uses = (n) => (n === 1 ? "used 1 time" : `used ${n || 0} times`);
</script>

<section class="mt-4" data-standing-rulings>
  {#each stuck as entry (entry.key)}
    <MutationSendStatus {entry} />
  {/each}
  <h2 class="m-0 text-meta">
    <button
      type="button"
      class="flex w-full items-center gap-2 rounded-md border border-line-subtle bg-panel px-3 py-2 text-left"
      aria-expanded={open}
      data-standing-rulings-toggle
      onclick={toggle}
    >
      <span class="font-semibold text-fg"
        >Standing rulings{state === "ready" ? ` · ${shown.length}` : ""}</span
      >
      <span class="ml-auto text-fg-muted">{open ? "Hide" : "Show"}</span>
    </button>
  </h2>
  {#if open}
    <div class="mt-2 space-y-2">
      {#if state === "loading"}
        <p class="text-meta text-fg-muted">Loading rulings…</p>
      {:else if state === "failed"}
        <p class="text-meta text-danger-text" role="alert">
          Couldn’t load standing rulings.
          <button type="button" class="ui-prose-link" onclick={load}
            >Retry</button
          >
        </p>
      {:else if !shown.length}
        <p class="text-meta text-fg-muted" data-standing-rulings-empty>
          None yet. An answer becomes a ruling when you tick “Make this a
          ruling” before answering.
        </p>
      {:else}
        <ul class="m-0 list-none space-y-2 p-0">
          {#each shown as ruling (ruling.id)}
            <li
              class="flex flex-wrap items-start gap-x-3 gap-y-1 rounded-md border border-line-subtle bg-panel px-3 py-2"
              data-standing-ruling={ruling.id}
            >
              <div class="min-w-0 flex-1">
                <p
                  class="m-0 text-meta font-medium text-fg [overflow-wrap:anywhere]"
                >
                  {ruling.question}
                </p>
                <p
                  class="m-0 mt-0.5 text-meta text-fg [overflow-wrap:anywhere]"
                >
                  {#if ruling.kind === "operating"}
                    {ruling.body}
                  {:else if ruling.kind === "not_a_decision"}
                    {ruling.requester
                      ? `Not a decision · from ${ruling.requester}`
                      : "Not a decision"}
                  {:else}
                    → {ruling.answer}
                  {/if}
                </p>
                <p class="m-0 mt-0.5 text-micro text-fg-muted">
                  {#if ruling.kind === "operating"}
                    Confirmed {formatUtcDay(ruling.decided_at)}
                  {:else}
                    {uses(ruling.uses)} · made {formatUtcDay(ruling.created_at)}
                  {/if}
                </p>
              </div>
              <button
                type="button"
                class="ui-btn-secondary"
                id={`revoke-${ruling.id}`}
                data-standing-ruling-revoke
                onclick={() => revoke(ruling)}>Revoke</button
              >
            </li>
          {/each}
        </ul>
      {/if}
      {#if cursor && state === "ready"}
        <button
          type="button"
          class="ui-btn-secondary"
          disabled={loadingMore}
          onclick={loadMore}
        >
          {loadingMore
            ? "Loading rulings…"
            : pageError
              ? "Retry"
              : "Load more rulings"}
        </button>
      {/if}
      {#if saveError}
        <p class="text-meta text-danger-text" role="alert">{saveError}</p>
      {/if}
    </div>
  {/if}
</section>
