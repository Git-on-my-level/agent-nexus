<script>
  import { askKindLabel } from "$lib/agentPresence.js";
  import Section from "$lib/components/page/Section.svelte";

  /**
   * Asks this agent is waiting on, each handed to the Inbox (where asks are
   * answered). Rendered only when there are some.
   * @type {{ asks: { ask: any, href: string, wait: string }[], workspaceHref: (path: string) => string }}
   */
  let { asks, workspaceHref } = $props();

  const tone = (severity) =>
    severity === "critical"
      ? "text-danger-text"
      : severity === "high"
        ? "text-warn-text"
        : "";
</script>

{#if asks.length}
  <Section id="agent-asks" label="Waiting on you" count={asks.length}>
    <ul class="pg-list">
      {#each asks as entry (entry.ask.id)}
        <li class="pg-row agent-ask" data-agent-open-ask>
          <span class="pg-row-lead"
            ><i class="pg-dot is-warn" aria-hidden="true"></i></span
          >
          <a
            class="pg-row-title hover:underline"
            href={workspaceHref(entry.href)}>{entry.ask.title}</a
          >
          <span class="pg-row-tags"></span>
          <span class="pg-row-detail"
            >{askKindLabel(entry.ask.kind)}{#if entry.ask.severity}{" · "}<span
                class={tone(entry.ask.severity)}>{entry.ask.severity}</span
              >{/if}{#if entry.ask.subject_title}{" · "}on {entry.ask
                .subject_title}{/if}</span
          >
          <span class="pg-row-meta">{entry.wait}</span>
          <span class="pg-row-trailing">
            <a
              class="text-xs font-medium text-accent-text hover:underline"
              href={workspaceHref(entry.href)}>Answer in Inbox</a
            >
          </span>
        </li>
      {/each}
    </ul>
  </Section>
{/if}
