<script>
  import { DECISION_KIND_LABELS, formatSpan } from "$lib/brief.js";
  import SignalBadge from "$lib/components/work/SignalBadge.svelte";
  import { effectiveReviewLinks, needsReview } from "$lib/reviewLinks.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import AskLintChip from "./AskLintChip.svelte";
  import ReviewLinks from "./ReviewLinks.svelte";
  import StakesBadges from "./StakesBadges.svelte";

  let {
    decision,
    shownDecision,
    organizationSlug,
    workspaceSlug,
    workspace,
    age,
    deadline,
    rich,
    full,
    pane,
    filedBatch,
    permalink,
  } = $props();
  let href = $derived(bindWorkspaceHref(organizationSlug, workspaceSlug));
</script>

<header class="space-y-1.5">
  <p
    class="flex flex-wrap items-center gap-x-2 gap-y-1 text-micro text-fg-muted"
  >
    <span class="ui-label mb-0"
      >{DECISION_KIND_LABELS[decision.kind] ?? decision.kind}</span
    >
    {#if decision.requestedBy}
      <span aria-hidden="true">·</span>
      <span data-author-chip title={decision.requestedBy.id}
        >from <span class="text-fg">{decision.requestedBy.display}</span></span
      >
    {/if}
    {#if workspace}<span aria-hidden="true">·</span><span>{workspace}</span
      >{/if}
    {#if age !== null}
      <span aria-hidden="true">·</span>
      <span class="tabular-nums">waiting {formatSpan(age)}</span>
    {/if}
    {#if deadline}
      <span aria-hidden="true">·</span>
      <span
        class={deadline.overdue ? "font-medium text-danger-text" : ""}
        data-source={`computed:${deadline.field}`}>{deadline.text}</span
      >
    {/if}
    {#if decision.priority}
      <SignalBadge
        tone={decision.priority === "p0" || decision.priority === "p1"
          ? "warn"
          : "neutral"}
        ><span data-source="computed:decisions.priority"
          >{decision.priority.toUpperCase()}</span
        ></SignalBadge
      >
    {/if}
    <StakesBadges stakes={decision.stakes} />
  </p>
  <h3
    class="{rich
      ? 'text-subtitle'
      : 'text-body font-medium'} text-fg [overflow-wrap:anywhere]"
    data-decision-title
  >
    {#if full || pane}
      {shownDecision.title}
    {:else}
      <a class="hover:underline" href={permalink} data-decision-link
        >{shownDecision.title}</a
      >
    {/if}
  </h3>
  {#if rich && !filedBatch}
    <ReviewLinks
      links={effectiveReviewLinks(
        shownDecision,
        organizationSlug,
        workspaceSlug,
      )}
      missing={needsReview(shownDecision)}
    />
  {/if}
  {#if decision.lint}
    <AskLintChip
      lint={decision.lint}
      whyDifferent={decision.whyDifferent}
      lintWaivers={decision.lintWaivers}
      {href}
      id={`${decision.ref}-${pane ? "pane" : full ? "full" : "card"}`}
    />
  {/if}
  {#if decision.blocksCount}
    <p
      class="text-meta text-fg-muted [overflow-wrap:anywhere]"
      data-source="computed:decisions.blocks"
    >
      Blocks {decision.blocksCount}{#if decision.blocks.length}: {decision.blocks
          .map((block) => block.title || block.ref)
          .join(", ")}{/if}
    </p>
  {/if}
</header>
