<script>
  import LinkedAskText from "./LinkedAskText.svelte";
  import DecisionChecklist from "./DecisionChecklist.svelte";
  import { safeSourceHref } from "$lib/work/presentation.js";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import { skipDecisions } from "$lib/decideSkip.js";
  let {
    decision,
    organizationSlug,
    workspaceSlug,
    allowRevisionToggle = false,
  } = $props();
  let showOriginal = $state(false);
  const shown = $derived(
    showOriginal && decision.presentationRewrite?.original
      ? {
          ...decision,
          ...decision.presentationRewrite.original,
          body: decision.body,
          evidence: decision.evidence,
        }
      : decision,
  );
  const hasProposalCopy = $derived(
    shown.situation ||
      shown.impact ||
      shown.recommendation ||
      shown.alternatives?.length ||
      shown.if_no_answer ||
      shown.details,
  );
</script>

<div class="text-meta leading-relaxed text-fg" data-decision-presentation>
  {#if allowRevisionToggle && decision.presentationRewrite}
    <p class="text-fg-muted" data-presentation-rewrite>
      {decision.presentationRewrite.undo
        ? "Rewrite undone"
        : "Rewritten for clarity"} by {decision.presentationRewrite
        .actorDisplay || decision.presentationRewrite.actorId} ·
      {#if decision.presentationRewrite.original}<button
          type="button"
          class="underline"
          aria-expanded={showOriginal}
          onclick={() => (showOriginal = !showOriginal)}
          >{showOriginal ? "Show current" : "Show original"}</button
        >{/if}
    </p>
    {#if showOriginal}<p><strong>{shown.title}</strong></p>{/if}
  {/if}

  {#if !hasProposalCopy && shown.body}
    <MarkdownRenderer source={shown.body} {organizationSlug} {workspaceSlug} />
  {/if}
  {#if shown.situation}
    <h4 class="font-semibold">What's happening</h4>
    {#each shown.situation.split(/\n\s*\n/) as paragraph}
      <p><LinkedAskText text={paragraph} /></p>
    {/each}
  {/if}
  {#if shown.impact}
    <h4 class="font-semibold">Why it matters</h4>
    {#each shown.impact.split(/\n\s*\n/) as paragraph}
      <p><LinkedAskText text={paragraph} /></p>
    {/each}
  {/if}
  {#if shown.recommendation}
    <h4 class="font-semibold">What I recommend</h4>
    <p><LinkedAskText text={shown.recommendation.action} /></p>
    <p><LinkedAskText text={shown.recommendation.why} /></p>{/if}
  {#if shown.alternatives?.length}
    <h4 class="font-semibold">Alternatives</h4>
  {/if}
  {#each shown.alternatives ?? [] as alternative}<p>
      <LinkedAskText text={alternative.action} />
      <LinkedAskText text={alternative.consequence} />
    </p>{/each}
  {#if shown.if_no_answer}
    <h4 class="font-semibold">If no answer</h4>
    <p><LinkedAskText text={shown.if_no_answer} /></p>
  {/if}
  {#if shown.details || (hasProposalCopy && shown.body) || shown.evidence?.length}
    <details>
      <summary>Details and evidence</summary>
      <MarkdownRenderer
        source={[shown.details, hasProposalCopy && shown.body]
          .filter(Boolean)
          .join("\n\n")}
        {organizationSlug}
        {workspaceSlug}
      />
      {#each shown.evidence ?? [] as evidence}<p>
          {#if safeSourceHref(evidence.url)}<a
              href={safeSourceHref(evidence.url)}
              rel="noreferrer">{evidence.label || evidence.url || "Evidence"}</a
            >{:else}{evidence.label || evidence.url || "Evidence"}{/if}
        </p>{/each}
    </details>
  {/if}
  {#if shown.items?.length}
    <DecisionChecklist items={shown.items} itemId={decision.inboxItemId} />
  {/if}
  {#if shown.checkedSources?.length || shown.missingContext}
    <details data-ask-provenance>
      <summary>Verified by agent / Not visible to agent</summary>
      {#each shown.checkedSources ?? [] as source}
        <p>Checked {source.ref}{source.note ? ` — ${source.note}` : ""}</p>
      {/each}
      {#if shown.missingContext}<p>Not visible: {shown.missingContext}</p>{/if}
    </details>
  {/if}
  {#if decision.possiblyMoot?.flagged}
    <p data-possibly-moot>
      {decision.possiblyMoot.reason || "This ask may already be decided."}
      <button
        type="button"
        class="ui-prose-link"
        data-mark-moot
        onclick={() => skipDecisions([decision])}>Mark moot</button
      >
    </p>
  {/if}
</div>

<style>
  [data-decision-presentation] > h4:not(:first-child),
  [data-decision-presentation] > p + p,
  [data-decision-presentation] > details {
    margin-top: 0.75rem;
  }
</style>
