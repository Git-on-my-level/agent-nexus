<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";
  import { deadlineCue, stripLeadEcho } from "$lib/inboxThreadModel.js";
  import {
    askContext,
    evidenceFacts,
    isLongProse,
    lintNotes,
  } from "$lib/inboxDecisionModel.js";

  /**
   * What an ask is about, in reading order: the situation (markdown), its
   * impact, then one quiet line of stakes and the deadline. A
   * recommendation no option carries reads as a callout; one that an option
   * carries shows on that option instead.
   *
   * @type {{
   *   entry: any,
   *   now: number,
   *   open: boolean,
   *   recommendationOnOption?: boolean,
   *   organizationSlug?: string,
   *   workspaceSlug?: string,
   *   subject?: string,
   * }}
   */
  let {
    entry,
    now,
    open,
    recommendationOnOption = false,
    organizationSlug = "",
    workspaceSlug = "",
    /** The thread's title: an opening paragraph that repeats it is dropped. */
    subject = "",
  } = $props();

  const ctx = $derived(askContext(entry));
  const prose = $derived(
    ctx.situation ? stripLeadEcho(ctx.situation, subject) : ctx.details,
  );
  // Opening prose is clamped, so the options stay in reach of a long ask.
  const long = $derived(isLongProse(prose));
  let full = $state(false);
  const proseId = $props.id();
  const evidence = $derived(evidenceFacts(entry));
  const lint = $derived(lintNotes(entry));
  const due = $derived(open ? deadlineCue(ctx.decideBy, now) : null);
  const stakes = $derived(open ? ctx.stakes : []);
  const rec = $derived(
    open && !recommendationOnOption && ctx.recommendation.action
      ? ctx.recommendation
      : null,
  );
</script>

{#if lint.length}
  <details class="ask-lint" data-ask-lint>
    <summary><Icon name="info" />Unstructured source</summary>
    <ul>
      {#each lint as message, i (i)}<li>{message}</li>{/each}
    </ul>
  </details>
{/if}
{#if prose}
  <div
    class="prose ask-prose"
    class:is-clamped={long && !full}
    id={proseId}
    data-ask-prose
  >
    <MarkdownRenderer source={prose} {organizationSlug} {workspaceSlug} />
  </div>
  {#if long}
    <button
      class="text-btn ask-prose-toggle"
      type="button"
      aria-expanded={full}
      aria-controls={proseId}
      onclick={() => (full = !full)}
      >{full ? "Show less" : "Show full text"}<Icon
        name={full ? "chevU" : "chevD"}
      /></button
    >
  {/if}
{/if}
{#if ctx.situation && ctx.details && ctx.details !== ctx.situation}
  <details class="ask-details">
    <summary>Details</summary>
    <div class="prose">
      <MarkdownRenderer
        source={ctx.details}
        {organizationSlug}
        {workspaceSlug}
      />
    </div>
  </details>
{/if}
{#if ctx.impact}
  <p class="ask-fact" data-ask-impact>
    <span class="ask-fact-label">Impact</span>
    <span class="ask-fact-text">{ctx.impact}</span>
  </p>
{/if}
{#if evidence.length}
  <dl class="ask-evidence" data-ask-evidence>
    {#each evidence as fact, i (i)}
      <dt>{fact.label}</dt>
      <dd>{fact.value}</dd>
    {/each}
  </dl>
{/if}
{#if rec}
  <p class="ask-recommendation" data-ask-recommendation>
    <Icon name="spark" />
    <span
      ><b>Recommended: {rec.action}</b>{#if rec.why}<span
          class="ask-recommendation-why">{rec.why}</span
        >{/if}</span
    >
  </p>
{/if}
{#if stakes.length || due}
  <div class="decision-meta">
    {#if stakes.length}
      <span>
        <Icon name="shield" />
        <span>
          {#each stakes as s, i (i)}{#if i}<span class="sep">·</span>{/if}<span
              class="tone-{s.tone}">{s.text}</span
            >{/each}
        </span>
      </span>
    {/if}
    {#if due}
      <span
        class="decision-due"
        class:tone-danger={due.tone === "danger"}
        title={formatAbsoluteDateTime(ctx.decideBy)}
        data-ask-decide-by><Icon name="clock" />Decide {due.text}</span
      >
    {/if}
  </div>
{/if}
