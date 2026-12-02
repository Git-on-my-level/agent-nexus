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
  import { mutationOutbox } from "$lib/mutationOutbox.js";
  import { POLICY_OPERATIONS } from "$lib/askPolicySend.js";
  import { enqueuePolicyRestore, restoreTarget } from "$lib/askPolicyWork.js";

  let { active = null, href = "", disabled = false } = $props();

  let versions = $state([]);
  let next = $state(0);
  let state = $state("idle"); // idle | loading | ready | failed
  let confirming = $state(0);
  let saving = $state(false);
  let loadingMore = $state(false);
  let pageError = $state(false);
  let saveError = $state("");
  let request = 0;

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
    if ($readerScope) {
      versions = [];
      next = 0;
      confirming = 0;
      saving = false;
      saveError = "";
      void load();
    }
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
    ($mutationOutbox ?? []).some(
      (entry) => entry.target === restoreTarget(version.version),
    );

  async function restore(version) {
    if (disabled || saving) return;
    saving = true;
    saveError = "";
    const scope = $readerScope;
    try {
      await enqueuePolicyRestore(version, active, { href });
      if (scope === $readerScope) confirming = 0;
    } catch {
      if (scope === $readerScope)
        saveError = "This device couldn’t save your restore request.";
    } finally {
      if (scope === $readerScope) saving = false;
    }
  }
</script>

<section class="space-y-2" aria-labelledby="ask-policy-history">
  <h2 id="ask-policy-history" class="m-0 text-meta font-semibold text-fg">
    History
  </h2>
  {#if state === "loading"}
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
              >{STATUS[version.status] ?? version.status}</span
            >
            <span
              class="min-w-0 flex-1 text-meta text-fg [overflow-wrap:anywhere]"
              >{version.change_note || "No note"}</span
            >
            {#if restorable(version) && !pending(version) && confirming !== version.version}
              <button
                type="button"
                class="text-meta text-accent-text hover:text-accent-hover disabled:opacity-60 max-lg:min-h-11"
                {disabled}
                data-policy-restore={version.version}
                onclick={() => (confirming = version.version)}>Restore</button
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
          {#if confirming === version.version}
            <div
              class="flex flex-wrap items-center gap-2 rounded-md border border-line bg-bg-soft px-3 py-2"
              role="group"
              aria-label={`Restore version ${version.version}`}
            >
              <p class="m-0 w-full text-meta text-fg">
                Restore the notes and rules from version {version.version} as a new
                version?
              </p>
              <button
                type="button"
                class="ui-btn-primary max-lg:min-h-11"
                disabled={disabled || saving}
                onclick={() => restore(version)}>Restore</button
              >
              <button
                type="button"
                class="ui-btn-secondary max-lg:min-h-11"
                disabled={saving}
                onclick={() => (confirming = 0)}>Cancel</button
              >
            </div>
          {/if}
          {#if pending(version)}
            <MutationSendStatus target={restoreTarget(version.version)} />
          {/if}
        </li>
      {/each}
    </ol>
    {#if next}
      <button
        type="button"
        class="ui-btn-secondary"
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
