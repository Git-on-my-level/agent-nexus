<script>
  /**
   * Proposed changes to "How I like to be asked", as Decide items. Each
   * shows who proposed it and why, the change as plain sentences (and the
   * notes as a text diff), the reader's own words the proposer quoted, and
   * the asks it is based on. Confirm or Reject goes through the durable
   * outbox. A change that loosens what agents must do is marked: only a
   * person acting here can confirm it.
   */
  import { onMount } from "svelte";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession.js";
  import { readerScope } from "$lib/readerScope.js";
  import {
    actorRegistry,
    lookupActorDisplayName,
    principalRegistry,
  } from "$lib/actorSession";
  import InfoTip from "$lib/components/InfoTip.svelte";
  import MutationSendStatus from "$lib/components/MutationSendStatus.svelte";
  import RefChip from "$lib/components/RefChip.svelte";
  import Time from "$lib/time/Time.svelte";
  import {
    mutationConfirmations,
    mutationOutbox,
  } from "$lib/mutationOutbox.js";
  import {
    askPolicy,
    decisionTarget,
    enqueuePolicyDecision,
    loadAskPolicy,
    watchAskPolicyConfirmations,
  } from "$lib/askPolicyWork.js";
  import { notesChanged, notesDiff, rulesDiff } from "$lib/askPolicyDiff.js";

  /** `href(path)` for this workspace. */
  let { href } = $props();

  let errors = $state({});
  let busy = $state({});

  onMount(() => {
    watchAskPolicyConfirmations();
  });

  $effect(() => {
    if ($readerScope) {
      errors = {};
      busy = {};
      void loadAskPolicy({ force: true });
    }
  });

  let policy = $derived(
    $askPolicy.scope === $readerScope ? $askPolicy.data : null,
  );
  let active = $derived(policy?.active ?? null);
  let canDecide = $derived(
    !$authenticatedAgent || isHumanWorkspacePrincipal($authenticatedAgent),
  );
  let proposals = $derived(
    (policy?.proposed ?? []).filter(
      (version) =>
        version?.status === "proposed" &&
        version.rules &&
        !$mutationConfirmations[decisionTarget(version.version)],
    ),
  );
  const pending = (version) =>
    ($mutationOutbox ?? []).find(
      (entry) => entry.target === decisionTarget(version.version),
    );
  const who = (id) =>
    lookupActorDisplayName(id, $actorRegistry, $principalRegistry);
  const eventLabel = (ref) => {
    const id = String(ref).replace(/^event:/, "");
    return id.length > 10 ? `${id.slice(0, 10)}…` : id;
  };

  async function decide(version, confirm) {
    const key = version.version;
    if (!canDecide || busy[key] || pending(version)) return;
    const scope = $readerScope;
    busy = { ...busy, [key]: true };
    errors = { ...errors, [key]: "" };
    try {
      await enqueuePolicyDecision(version, confirm, {
        href: href("/decide"),
      });
    } catch {
      if (scope === $readerScope)
        errors = {
          ...errors,
          [key]: "This device couldn’t save your choice.",
        };
    } finally {
      if (scope === $readerScope) busy = { ...busy, [key]: false };
    }
  }
</script>

{#if proposals.length}
  <section
    class="space-y-3"
    aria-label="Proposed changes to how you like to be asked"
  >
    {#each proposals as version (version.version)}
      {@const changes = rulesDiff(active?.rules, version.rules)}
      {@const notes = notesDiff(active?.notes_md ?? "", version.notes_md ?? "")}
      {@const entry = pending(version)}
      <article
        class="space-y-3 rounded-md border border-line-subtle bg-panel px-4 py-4"
        data-policy-proposal={version.version}
        aria-labelledby={`policy-proposal-${version.version}`}
      >
        <header class="space-y-1.5">
          <p
            class="flex flex-wrap items-center gap-x-2 gap-y-1 text-micro text-fg-muted"
          >
            <span class="ui-label mb-0">Preferences change</span>
            {#if version.created_by}
              <span aria-hidden="true">·</span>
              <span data-author-chip
                >from <span class="text-fg">{who(version.created_by)}</span
                ></span
              >
            {/if}
            {#if version.created_at}
              <span aria-hidden="true">·</span>
              <Time value={version.created_at} />
            {/if}
          </p>
          <h3
            class="text-body font-medium text-fg [overflow-wrap:anywhere]"
            id={`policy-proposal-${version.version}`}
          >
            {version.change_note || `Version ${version.version}`}
          </h3>
          {#if version.relaxes}
            <p
              class="flex flex-wrap items-center gap-1.5 text-micro font-medium text-warn-text"
              data-policy-relaxes
            >
              Loosens what agents must do
              <InfoTip
                label="Why only you can confirm this"
                text="A person must confirm this change directly in Decide because it relaxes enforcement."
              />
            </p>
          {/if}
        </header>

        {#if changes.length}
          <div>
            <p class="ui-label">What changes</p>
            <ul class="m-0 list-none space-y-1.5 p-0 text-meta">
              {#each changes as change (change.key)}
                <li
                  class="[overflow-wrap:anywhere]"
                  data-policy-change={change.kind}
                >
                  {#if change.kind === "changed"}
                    <span
                      class="text-fg-muted line-through decoration-fg-subtle"
                      >{change.before}</span
                    >
                    <span class="block text-fg">{change.after}</span>
                  {:else if change.kind === "added"}
                    <span class="text-fg"
                      ><span class="sr-only">Added: </span>{change.after}</span
                    >
                  {:else}
                    <span
                      class="text-fg-muted line-through decoration-fg-subtle"
                      ><span class="sr-only"
                        >Removed:
                      </span>{change.before}</span
                    >
                  {/if}
                  {#if change.loosens}
                    <span class="text-micro text-warn-text"> · loosens</span>
                  {/if}
                </li>
              {/each}
            </ul>
          </div>
        {/if}

        {#if notesChanged(notes)}
          <div>
            <p class="ui-label">Your notes for agents</p>
            <div
              class="overflow-x-auto rounded-md border border-line-subtle bg-bg-soft py-1.5 text-meta"
              data-policy-notes-diff
            >
              {#each notes as line, index (index)}
                <p
                  class="m-0 whitespace-pre-wrap px-3 [overflow-wrap:anywhere] {line.type ===
                  'add'
                    ? 'bg-ok-soft text-fg'
                    : line.type === 'del'
                      ? 'text-fg-muted line-through decoration-fg-subtle'
                      : 'text-fg-muted'}"
                >
                  <span class="sr-only"
                    >{line.type === "add"
                      ? "Added: "
                      : line.type === "del"
                        ? "Removed: "
                        : ""}</span
                  >{line.text || " "}
                </p>
              {/each}
            </div>
          </div>
        {/if}

        {#if version.source_quote}
          <figure class="m-0">
            <figcaption class="ui-label">What you said</figcaption>
            <blockquote
              class="m-0 whitespace-pre-wrap border-l border-line pl-3 text-meta text-fg [overflow-wrap:anywhere]"
            >
              {version.source_quote}
            </blockquote>
          </figure>
        {/if}

        {#if version.evidence?.length}
          <p
            class="m-0 flex flex-wrap items-center gap-1.5 text-micro text-fg-muted"
          >
            <span>Based on</span>
            {#each version.evidence as ref (ref)}
              <RefChip href={href(`/r/${encodeURIComponent(ref)}`)} title={ref}
                ><span class="font-mono">{eventLabel(ref)}</span></RefChip
              >
            {/each}
          </p>
        {/if}

        {#if entry}
          <MutationSendStatus target={decisionTarget(version.version)} />
        {:else if canDecide}
          <div class="flex flex-wrap gap-2">
            <button
              type="button"
              class="ui-btn-primary max-lg:min-h-11"
              disabled={busy[version.version]}
              data-policy-confirm
              onclick={() => decide(version, true)}>Confirm change</button
            >
            <button
              type="button"
              class="ui-btn-secondary max-lg:min-h-11"
              disabled={busy[version.version]}
              data-policy-reject
              onclick={() => decide(version, false)}>Reject</button
            >
            <a
              class="inline-flex items-center px-1 text-meta text-fg-muted hover:text-fg max-lg:min-h-11"
              href={href("/decide/preferences")}>See all preferences</a
            >
          </div>
        {/if}
        {#if errors[version.version]}
          <p class="text-meta text-danger-text" role="alert">
            {errors[version.version]}
          </p>
        {/if}
      </article>
    {/each}
  </section>
{/if}
