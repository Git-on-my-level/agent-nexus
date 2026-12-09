<script>
  import { taskPath } from "$lib/agentPresence.js";
  import WorkSummary from "$lib/components/WorkSummary.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Time from "$lib/time/Time.svelte";
  import { workSummaryModel } from "$lib/workSummary.js";

  /**
   * Recent initiatives the agent is assigned, most recently updated first,
   * each with its computed summary (core sends it with `summary=1`). Hidden
   * when there are none.
   *
   * @type {{ cards: any[], truncated?: boolean, now: number, workspaceHref: (path: string) => string }}
   */
  let { cards, truncated = false, now, workspaceHref } = $props();

  /**
   * `/agents/{id}` returns every card assigned to the agent with no limit of
   * its own, so the page imposes one: twenty is a glance, and one
   * `refs.resolve` batch (the contract caps a batch at 200).
   */
  const LIMIT = 20;

  /**
   * The window shown, most recently updated first. Core returns cards in
   * board, column and rank order, so slicing what arrives would cut the card
   * the agent is on right now. Cards with no instant sort last.
   */
  let recent = $derived.by(() => {
    const at = (card) => {
      const parsed = Date.parse(card?.updated_at ?? "");
      return Number.isFinite(parsed) ? parsed : -Infinity;
    };
    return [...(Array.isArray(cards) ? cards : [])]
      .sort((a, b) => at(b) - at(a))
      .slice(0, LIMIT);
  });
  let total = $derived(cards?.length ?? 0);

  function cardRef(card) {
    return String(card?.ref || `card:${card?.handle ?? ""}`).trim();
  }
</script>

{#if recent.length}
  <Section
    id="agent-tasks"
    label="Recent initiatives"
    count={truncated ? `${total}+` : total}
  >
    <ul class="pg-list" data-agent-tasks>
      {#each recent as card (card.id)}
        <!--
          Two rows on a phone, one on a desktop: as a single flex row a loud
          status left the task link zero pixels wide at 390px.
        -->
        <li
          class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 border-b border-hairline px-2 py-2 last:border-b-0 sm:grid-cols-[minmax(10rem,1fr)_auto_auto]"
        >
          <a
            class="col-start-1 row-start-1 min-w-0 truncate text-sm text-primary hover:underline"
            href={workspaceHref(taskPath(cardRef(card)))}>{card.title}</a
          >
          <!-- The shared summary, not the stored column: a card an agent is
               working could sit in `in_progress` with a blocked plan. -->
          <span
            class="col-span-2 row-start-2 min-w-0 text-xs text-secondary sm:col-span-1 sm:col-start-2 sm:row-start-1"
          >
            <WorkSummary
              summary={workSummaryModel(card, { now })}
              density="row"
              title={card.title}
              {now}
            />
          </span>
          <span
            class="col-start-2 row-start-1 w-16 text-right text-xs tabular-nums text-tertiary sm:col-start-3"
            ><Time value={card.updated_at} {now} /></span
          >
        </li>
      {/each}
    </ul>
    {#if total > recent.length || truncated}
      <!-- Say what was left out rather than implying this is all of it. -->
      <p class="mt-1 px-2 text-xs text-tertiary" data-agent-tasks-capped>
        Showing the {recent.length} most recently updated of {truncated
          ? `at least ${total}`
          : total}.
      </p>
    {/if}
  </Section>
{/if}
