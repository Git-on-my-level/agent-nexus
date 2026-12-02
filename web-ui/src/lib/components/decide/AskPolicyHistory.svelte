<script>
  /**
   * Every version of "How I like to be asked": who made it, when and why.
   * A version that was once in use can be restored; restoring saves it
   * again as a new version, through the durable outbox, and never edits
   * history.
   */
  import { onMount } from "svelte";
  import { coreClient } from "$lib/coreClient";
  import { readerScope } from "$lib/readerScope.js";
  import {
    actorRegistry,
    lookupActorDisplayName,
    principalRegistry,
  } from "$lib/actorSession";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import Time from "$lib/time/Time.svelte";
  import { discardMutation, mutationOutbox } from "$lib/mutationOutbox.js";
  import { POLICY_OPERATIONS, policyEditConflict } from "$lib/askPolicySend.js";
  import {
    enqueuePolicyRestore,
    loadAskPolicy,
    restoreTarget,
  } from "$lib/askPolicyWork.js";

  import { notesChanged, notesDiff, rulesDiff } from "$lib/askPolicyDiff.js";

  let { active = null, href = "", disabled = false } = $props();

  let versions = $state([]);
  let next = $state(0);
  let state = $state("idle"); // idle | loading | ready | failed
  let confirming = $state(null);
  let reviewing = $state(false);
  let saving = $state(false);
  let loadingMore = $state(false);
  let pageError = $state(false);
  let saveError = $state("");
  let request = 0;
  let restoreConflicts = $derived(
    $mutationOutbox.filter(
      (entry) =>
        policyEditConflict(entry) &&
        entry.target?.startsWith("ask-policy:restore:"),
    ),
  );
  let changes = $derived(
    confirming
      ? rulesDiff(confirming.base.rules, confirming.version.rules)
      : [],
  );
  let notes = $derived(
    confirming
      ? notesDiff(confirming.base.notes_md, confirming.version.notes_md)
      : [],
  );

  const STATUS = {
    active: "In use",
    proposed: "Waiting in Decide",
    superseded: "Replaced",
    rejected: "Rejected",
    withdrawn: "Withdrawn",
  };
  const who = (id) =>
    id ? lookupActorDisplayName(id, $actorRegistry, $principalRegistry) : "";

  async function load(before = 0) {
    const id = ++request;
    const scope = $readerScope;
    pageError = false;
    loadingMore = Boolean(before);
    if (!before) state = "loading";
    try {
      const page = await coreClient.listAskPolicyVersions({
        limit: 20,
        ...(before ? { before } : {}),
      });
      if (scope !== $readerScope || id !== request) return;
      const rows = Array.isArray(page?.versions) ? page.versions : [];
      versions = before ? [...versions, ...rows] : rows;
      next = Number(page?.next_before) || 0;
      state = "ready";
    } catch {
      if (scope !== $readerScope || id !== request) return;
      if (before) pageError = true;
      else state = "failed";
    } finally {
      if (scope === $readerScope && id === request) loadingMore = false;
    }
  }

  $effect(() => {
    const scope = $readerScope;
    versions = [];
    next = 0;
    state = "idle";
    confirming = null;
    reviewing = false;
    saving = false;
    saveError = "";
    if (scope) void load();
  });

  onMount(() => {
    const reread = (event) => {
      if (
        event.detail?.scope === $readerScope &&
        POLICY_OPERATIONS.includes(event.detail?.operation)
      )
        void load();
    };
    window.addEventListener("anx:mutation-confirmed", reread);
    return () => window.removeEventListener("anx:mutation-confirmed", reread);
  });

  const restorable = (version) =>
    version.status === "superseded" && !version.archived && version.rules;
  const pending = (version) =>
    $mutationOutbox.findLast(
      (entry) => entry.target === restoreTarget(version.version),
    );

  async function reviewLatest(entry) {
    if (disabled || reviewing || saving) return;
    const scope = $readerScope;
    reviewing = true;
    saveError = "";
    try {
      const base = (await loadAskPolicy({ force: true }))?.active;
      if (scope !== $readerScope) return;
      if (!base) {
        saveError = "The latest preferences couldn’t be loaded. Try again.";
        return;
      }
      const version = {
        ...entry.request.body,
        version: Number(entry.target.split(":").at(-1)),
      };
      confirming = { version, base, failedKey: entry.key };
    } finally {
      if (scope === $readerScope) reviewing = false;
    }
  }

  async function restore() {
    if (disabled || saving || reviewing || !confirming) return;
    saving = true;
    saveError = "";
    const scope = $readerScope;
    const { version, base, failedKey } = confirming;
    try {
      await enqueuePolicyRestore(version, base, { href });
      if (scope !== $readerScope) return;
      confirming = null;
      if (failedKey) await discardMutation(failedKey);
    } catch {
      if (scope === $readerScope)
        saveError = confirming
          ? "This device couldn’t save your restore request."
          : "The new restore was saved. This device couldn’t clear the earlier request.";
    } finally {
      if (scope === $readerScope) saving = false;
    }
  }
</script>

<section class="space-y-2" aria-labelledby="ask-policy-history">
  <h2 id="ask-policy-history" class="m-0 text-meta font-semibold text-fg">
    History
  </h2>
  {#each restoreConflicts as entry (entry.key)}
    <p class="text-meta text-warn-text" role="status">
      Preferences changed before version {entry.target.split(":").at(-1)} could be
      restored.
      <button
        type="button"
        class="ui-prose-link max-lg:min-h-11"
        disabled={disabled || reviewing || saving}
        onclick={() => reviewLatest(entry)}
        >{reviewing ? "Loading latest…" : "Review the latest"}</button
      >
    </p>
  {/each}
  {#if confirming}
    <div
      class="space-y-2 rounded-md border border-line bg-bg-soft px-3 py-2"
      role="group"
      aria-label={`Restore version ${confirming.version.version}`}
    >
      <p class="m-0 text-meta text-fg">
        Restore version {confirming.version.version} over version {confirming
          .base.version}?
      </p>
      {#if changes.some((change) => change.loosens)}
        <p class="m-0 text-meta font-medium text-warn-text">
          This restore loosens your preferences.
        </p>
      {/if}
      {#if changes.length}
        <ul class="m-0 list-disc space-y-1 pl-4 text-meta text-fg">
          {#each changes as change (change.key)}
            <li class="[overflow-wrap:anywhere]">
              {change.kind === "removed"
                ? `Remove: ${change.before}`
                : change.after}
            </li>
          {/each}
        </ul>
      {/if}
      {#if notesChanged(notes)}
        <div class="max-h-64 overflow-auto text-meta text-fg">
          <p class="ui-label">Changes to your notes</p>
          {#each notes as line, index (index)}
            {#if line.type !== "same"}
              <p
                class="m-0 whitespace-pre-wrap [overflow-wrap:anywhere] {line.type ===
                'del'
                  ? 'line-through text-fg-muted'
                  : ''}"
              >
                <span class="sr-only"
                  >{line.type === "del" ? "Removed: " : "Added: "}</span
                >{line.text || " "}
              </p>
            {/if}
          {/each}
        </div>
      {/if}
      <div class="flex flex-wrap gap-2">
        <button
          type="button"
          class="ui-btn-primary max-lg:min-h-11"
          disabled={disabled || saving}
          onclick={restore}>Restore</button
        >
        <button
          type="button"
          class="ui-btn-secondary max-lg:min-h-11"
          disabled={saving}
          onclick={() => (confirming = null)}>Cancel</button
        >
      </div>
    </div>
  {/if}
  {#if state === "idle" || state === "loading"}
    <p class="text-meta text-fg-muted">Loading versions…</p>
  {:else if state === "failed"}
    <p class="text-meta text-danger-text" role="alert">
      Couldn’t load the history.
      <button type="button" class="ui-prose-link" onclick={() => load()}
        >Retry</button
      >
    </p>
  {:else if !versions.length}
    <p class="text-meta text-fg-muted">No versions yet.</p>
  {:else}
    <ol
      class="m-0 list-none divide-y divide-line-subtle overflow-hidden rounded-md border border-line-subtle bg-panel p-0"
    >
      {#each versions as version (version.version)}
        {@const entry = pending(version)}
        <li
          class="space-y-1.5 px-3 py-2.5"
          data-policy-version={version.version}
        >
          <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
            <span class="font-mono text-micro text-fg-muted"
              >v{version.version}</span
            >
            <span
              class="text-micro {version.status === 'active'
                ? 'font-medium text-ok-text'
                : 'text-fg-muted'}"
              >{STATUS[version.status] ?? "Status unavailable"}</span
            >
            <span
              class="min-w-0 flex-1 text-meta text-fg [overflow-wrap:anywhere]"
              >{version.change_note || "No note"}</span
            >
            {#if restorable(version) && !entry && confirming?.version.version !== version.version}
              <button
                type="button"
                class="text-meta text-accent-text hover:text-accent-hover disabled:opacity-60 max-lg:min-h-11"
                {disabled}
                data-policy-restore={version.version}
                onclick={() => (confirming = { version, base: active })}
                >Restore</button
              >
            {/if}
          </div>
          <p class="m-0 text-micro text-fg-muted">
            {#if version.created_by}{version.status === "proposed"
                ? "Proposed by"
                : "By"}
              {who(version.created_by)} ·
            {/if}
            <Time value={version.created_at} />
            {#if version.decided_by && version.decided_by !== version.created_by}
              · decided by {who(version.decided_by)}
            {/if}
          </p>
          {#if entry && !policyEditConflict(entry)}
            <MutationSendStatus {entry} />
          {/if}
        </li>
      {/each}
    </ol>
    {#if next}
      <button
        type="button"
        class="ui-btn-secondary max-lg:min-h-11"
        disabled={loadingMore}
        onclick={() => load(next)}
        >{loadingMore
          ? "Loading versions…"
          : pageError
            ? "Retry loading older versions"
            : "Show older versions"}</button
      >
    {/if}
  {/if}
  {#if saveError}
    <p class="text-meta text-danger-text" role="alert">{saveError}</p>
  {/if}
</section>
