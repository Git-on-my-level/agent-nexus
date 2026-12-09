<script>
  import Section from "$lib/components/page/Section.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import AnxRefChip from "$lib/components/AnxRefChip.svelte";
  import { isChipRef } from "$lib/refResolve.js";
  import { formatAbsoluteDateTime, formatTimestamp } from "$lib/time/format.js";
  import { humanizeInstants, safeSourceHref } from "$lib/work/presentation.js";
  import {
    observationHistory,
    observationStatusLabel,
    observationStatusTone,
  } from "$lib/work/evidence.js";

  /**
   * One Activity timeline for an initiative: the runs reported against it
   * and every reader observation, newest first, in the Inbox's system-event
   * grammar (icon · what happened · time on the right). Repeated identical
   * reads fold into one line ("× 4, between … and …").
   *
   * @type {{
   *   observations: any[],
   *   executions?: any[],
   *   hasMore?: boolean,
   *   loading?: boolean,
   *   onLoadMore?: () => void,
   *   chips: Record<string, any>,
   * }}
   */
  let {
    observations,
    executions = [],
    hasMore = false,
    loading = false,
    onLoadMore,
    chips,
  } = $props();

  const ICONS = { ok: "done", warn: "alert", danger: "alert" };
  let history = $derived(observationHistory(observations));
  let count = $derived(
    hasMore ? null : history.length + (executions?.length ?? 0),
  );
</script>

{#if history.length || executions?.length}
  <Section label="Activity" {count} data-initiative-activity>
    <ol class="pg-timeline">
      {#each executions ?? [] as execution, index (execution.run_id || index)}
        {@const href = safeSourceHref(execution.url)}
        <li class="pg-event" data-initiative-run>
          <Icon name="run" />
          <span class="pg-event-body break-words">
            <b>Run</b>
            {#if href}<a
                class="text-accent-text hover:underline"
                {href}
                target="_blank"
                rel="noreferrer">{execution.authority} · {execution.run_id} ↗</a
              >{:else}{execution.authority} · {execution.run_id}{/if}
            <span class="block text-xs text-tertiary"
              >{[
                execution.host,
                execution.harness,
                execution.agent,
                execution.model,
              ]
                .filter(Boolean)
                .join(" · ") ||
                "Context not reported"}{#if execution.result_ref}
                · <span class="font-mono">{execution.result_ref}</span
                >{/if}</span
            >
          </span>
        </li>
      {/each}
      {#each history as row, index (row.observation.id || index)}
        {@const observation = row.observation}
        {@const tone = observationStatusTone(observation)}
        <li
          class="pg-event"
          class:is-danger={tone === "danger"}
          class:is-ok={tone === "ok"}
          data-initiative-observation
        >
          <Icon name={ICONS[tone] ?? "eye"} />
          <span class="pg-event-body break-words">
            <b
              >{observationStatusLabel(observation)}{#if row.count > 1}{" "}× {row.count}{/if}</b
            >
            {#if row.group}
              {#if row.message}<span class="block text-xs"
                  >{humanizeInstants(row.message)}</span
                >{/if}
            {:else if observation.evidence?.length}
              {#each observation.evidence.filter((entry) => entry?.ref && isChipRef(entry.ref)) as entry (entry.ref)}
                <AnxRefChip refValue={entry.ref} {...chips} />
              {/each}
              <span class="text-xs text-tertiary"
                >· {observation.evidence.length === 1
                  ? "1 link"
                  : `${observation.evidence.length} links`}</span
              >
            {/if}
          </span>
          <span class="pg-event-time">
            {#if row.count > 1}<time
                datetime={row.oldest}
                title={formatAbsoluteDateTime(row.oldest)}
                >{formatTimestamp(row.oldest)}</time
              > –
            {/if}<time
              datetime={observation.observed_at}
              title={formatAbsoluteDateTime(observation.observed_at)}
              >{formatTimestamp(observation.observed_at) ||
                "time unknown"}</time
            >
          </span>
        </li>
      {/each}
    </ol>
    {#if hasMore}<button
        class="pg-fold mt-2 w-fit"
        type="button"
        disabled={loading}
        onclick={onLoadMore}
        >{loading ? "Loading…" : "Older observations"}</button
      >{/if}
  </Section>
{/if}
