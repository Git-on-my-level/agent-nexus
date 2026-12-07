<script>
  /**
   * Standing rulings: the answers the reader made durable, and the kinds of
   * ask they sent back for good. Collapsed until opened; the list is read
   * only then. A ruling with a matcher reads as one sentence with its mode;
   * one in shadow can be turned on ("Go live") when the preferences allow
   * its effect. Revoking and going live go through the durable outbox.
   */
  import { tick } from "svelte";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession.js";
  import { coreClient } from "$lib/coreClient";
  import { readerScope } from "$lib/readerScope.js";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import RulingMatcherSummary from "./RulingMatcherSummary.svelte";
  import {
    mutationConfirmations,
    mutationOutbox,
  } from "$lib/mutationOutbox.js";
  import {
    STANDING_OPERATIONS,
    enqueueRulingConfirm,
    enqueueRulingRevoke,
    liveRulingTarget,
    revokeTarget,
  } from "$lib/standingRulings.js";
  import { askPolicy, loadAskPolicy } from "$lib/askPolicyWork.js";
  import { isShadow, liveAllowed } from "$lib/rulingMatcher.js";
  import { formatAgo, formatUtcDay } from "$lib/time/format.js";

  /** `href` is Decide's own path; its preferences page sits under it. */
  let { href = "" } = $props();
  let preferencesHref = $derived(
    href ? `${href.replace(/\/$/, "")}/preferences` : "",
  );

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
    if (open) void loadAskPolicy();
  }

  let rules = $derived(
    $askPolicy.scope === $readerScope ? $askPolicy.data?.active?.rules : null,
  );
  let canDecide = $derived(isHumanWorkspacePrincipal($authenticatedAgent));
  const hasMatcher = (ruling) => Array.isArray(ruling?.matcher?.predicates);
  /** Confirmed live, here or in another tab: read as live at once. */
  const wentLive = (ruling) =>
    Boolean($mutationConfirmations?.[liveRulingTarget(ruling.ruling_id)]);
  const shadow = (ruling) =>
    hasMatcher(ruling) && isShadow(ruling.matcher) && !wentLive(ruling);
  const liveMatcher = (ruling) =>
    shadow(ruling) || !hasMatcher(ruling)
      ? ruling.matcher
      : { ...ruling.matcher, mode: "live" };
  const pendingLive = (ruling) =>
    ($mutationOutbox ?? []).some(
      (entry) => entry.target === liveRulingTarget(ruling.ruling_id),
    );

  async function goLive(ruling) {
    saveError = "";
    try {
      await enqueueRulingConfirm({
        id: ruling.ruling_id,
        question: ruling.question,
        contentDigest: ruling.content_digest,
        href,
        mode: "live",
        promote: true,
      });
    } catch {
      saveError =
        "Couldn’t save this on this device, so the ruling was not turned on.";
    }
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
        <ul
          class="m-0 list-none divide-y divide-line-subtle overflow-hidden rounded-md border border-line-subtle bg-panel p-0"
        >
          {#each shown as ruling (ruling.id)}
            <li
              class="flex flex-wrap items-start gap-x-3 gap-y-2 px-3 py-3"
              data-standing-ruling={ruling.id}
              data-ruling-mode={hasMatcher(ruling)
                ? shadow(ruling)
                  ? "shadow"
                  : "live"
                : undefined}
            >
              <div class="min-w-0 flex-1 space-y-1">
                <p
                  class="m-0 text-meta font-medium text-fg [overflow-wrap:anywhere]"
                >
                  {ruling.question}
                </p>
                {#if hasMatcher(ruling)}
                  <RulingMatcherSummary
                    matcher={liveMatcher(ruling)}
                    preview={ruling.preview}
                  />
                {/if}
                {#if ruling.body || !hasMatcher(ruling)}
                  <p class="m-0 text-meta text-fg [overflow-wrap:anywhere]">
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
                {/if}
                <p class="m-0 text-micro text-fg-muted">
                  {#if ruling.kind === "operating" && !hasMatcher(ruling)}
                    Confirmed {formatUtcDay(ruling.decided_at)}
                  {:else}
                    {uses(ruling.uses)}{#if ruling.last_used_at}
                      · last used {formatAgo(ruling.last_used_at)}{/if}
                    · {ruling.kind === "operating" ? "confirmed" : "made"}
                    {formatUtcDay(ruling.decided_at || ruling.created_at)}
                  {/if}
                </p>
                {#if shadow(ruling) && canDecide}
                  {@const gate = liveAllowed(ruling.matcher, rules)}
                  {#if pendingLive(ruling)}
                    <MutationSendStatus
                      target={liveRulingTarget(ruling.ruling_id)}
                    />
                  {:else if gate.ok}
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <button
                        type="button"
                        class="ui-btn-secondary max-lg:min-h-11"
                        data-standing-ruling-live
                        onclick={() => goLive(ruling)}>Go live</button
                      >
                      <span class="text-micro text-fg-muted"
                        >It starts acting on matching asks.</span
                      >
                    </div>
                  {:else}
                    <p class="m-0 text-micro text-fg-muted">
                      {gate.reason}
                      {#if gate.needsPolicy && preferencesHref}<a
                          class="ui-prose-link"
                          href={preferencesHref}>Change preferences</a
                        >{/if}
                    </p>
                  {/if}
                {/if}
              </div>
              {#if canDecide}
                <button
                  type="button"
                  class="ui-btn-secondary max-lg:min-h-11"
                  id={`revoke-${ruling.id}`}
                  data-standing-ruling-revoke
                  onclick={() => revoke(ruling)}>Revoke</button
                >
              {/if}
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
