<script>
  import { tooltip } from "$lib/actions/tooltip.js";
  import { taskPath, titleFromCardRef } from "$lib/agentPresence.js";
  import RunAttribution from "$lib/components/agents/RunAttribution.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * Notes and messages the agent wrote, newest first. Hidden when empty:
   * the Now section already says whether the agent has said anything.
   * @type {{ activity: any[], titles: Map<string, string>, now: number, workspaceHref: (path: string) => string }}
   */
  let { activity, titles, now, workspaceHref } = $props();

  const PREVIEW = 6;
  let showAll = $state(false);
  let visible = $derived(showAll ? activity : activity.slice(0, PREVIEW));
</script>

{#if activity.length}
  <Section
    id="agent-activity"
    label="Notes and messages"
    count={activity.length}
  >
    <ol class="pg-list">
      {#each visible as entry (entry.id)}
        <li
          class="border-b border-hairline px-2 py-2.5 last:border-b-0"
          data-agent-activity={entry.kind}
        >
          <p
            class="flex flex-wrap items-center gap-x-1.5 text-xs text-tertiary"
          >
            <span class="font-medium text-secondary"
              >{entry.kind === "note" ? "Note" : "Message"}</span
            >
            {#if entry.cardRef}
              <span aria-hidden="true">·</span>
              <a
                class="max-w-[24rem] truncate hover:text-primary hover:underline"
                href={workspaceHref(taskPath(entry.cardRef))}
                >{titleFromCardRef(entry.cardRef, titles) || entry.cardRef}</a
              >
            {/if}
            <span aria-hidden="true">·</span>
            <Time value={entry.at} {now} />
            <RunAttribution attribution={entry.runAttribution} />
          </p>
          <p
            class="clamp mt-0.5 text-sm text-primary"
            style:--clamp-lines="3"
            use:tooltip={{ text: entry.text, ifClipped: true }}
          >
            {entry.text}
          </p>
        </li>
      {/each}
    </ol>
    {#if activity.length > PREVIEW}
      <button class="pg-fold" type="button" onclick={() => (showAll = !showAll)}
        >{showAll
          ? "Show fewer"
          : `Show ${activity.length - PREVIEW} more`}</button
      >
    {/if}
  </Section>
{/if}
