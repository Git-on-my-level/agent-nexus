<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";

  /**
   * One watched loop behind a watcher ask: its card (a link), cadence, when
   * it last ran and who ran it, who it is assigned to, and its stop rule.
   *
   * @type {{
   *   fact: ReturnType<typeof import("$lib/inboxDecisionModel.js").loopFacts>[number],
   *   href?: string,
   * }}
   */
  let { fact, href = "" } = $props();

  const who = (p) => (p ? (p.host ? `${p.name} on ${p.host}` : p.name) : "");
  const sameRunner = $derived(
    Boolean(fact.assignee && fact.lastRunner) &&
      fact.assignee.id === fact.lastRunner.id,
  );
</script>

<div class="loop-fact" data-loop-fact={fact.ref}>
  <div class="loop-fact-head">
    <Icon name="run" />
    {#if href}
      <a class="loop-fact-title" {href} title={fact.ref}>{fact.title}</a>
    {:else}
      <span class="loop-fact-title">{fact.title}</span>
    {/if}
    {#if fact.cadence}<span class="loop-fact-cadence">{fact.cadence}</span>{/if}
  </div>
  <dl class="loop-fact-grid">
    <div>
      <dt>Last run</dt>
      <dd
        title={fact.lastRunAt
          ? formatAbsoluteDateTime(fact.lastRunAt)
          : undefined}
        data-loop-last-run
      >
        {fact.lastRunAge ||
          "No recorded run"}{#if fact.lastRunner && !sameRunner}<span
            class="loop-fact-sub">by {who(fact.lastRunner)}</span
          >{/if}
      </dd>
    </div>
    <div>
      <dt>Assignee</dt>
      <dd translate="no">
        {#if fact.assignee}{who(fact.assignee)}{:else if fact.lastRunner}{who(
            fact.lastRunner,
          )}<span class="loop-fact-sub">last runner</span>{:else}<span
            class="loop-fact-sub">Unassigned</span
          >{/if}
      </dd>
    </div>
    {#if fact.stopRule}
      <div class="is-wide">
        <dt>Stop rule</dt>
        <dd>{fact.stopRule}</dd>
      </div>
    {/if}
  </dl>
</div>
