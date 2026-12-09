<script>
  import {
    isRunActive,
    runDuration,
    runLabel,
    runStateLabel,
    taskPath,
    titleFromCardRef,
  } from "$lib/agentPresence.js";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * Recent runs as a hairline table. With none, the section is one quiet
   * line. `highlighted` is the run a "via run …" link pointed at.
   * @type {{ runs: any[], highlighted?: string, titles: Map<string, string>, now: number, workspaceHref: (path: string) => string }}
   */
  let { runs, highlighted = "", titles, now, workspaceHref } = $props();

  function tone(run) {
    if (isRunActive(run)) return "text-accent-text";
    if (run?.state === "failed") return "text-danger-text";
    if (run?.state === "completed") return "text-secondary";
    return "text-tertiary";
  }
</script>

<div id="runs" class="scroll-mt-6">
  <Section
    id="agent-runs"
    label="Recent runs"
    count={runs.length || null}
    quiet={runs.length
      ? ""
      : "No runs yet. Runs launched with agentctl run appear here."}
  >
    <div class="overflow-x-auto">
      <table class="w-full min-w-[36rem] text-left text-sm">
        <thead class="text-xs text-tertiary">
          <tr class="border-b border-hairline">
            <th class="py-1.5 pl-2 pr-2 font-medium">Run</th>
            <th class="px-2 py-1.5 font-medium">State</th>
            <th class="px-2 py-1.5 font-medium">Runtime</th>
            <th class="px-2 py-1.5 text-right font-medium">Duration</th>
            <th class="px-2 py-1.5 font-medium">Result</th>
            <th class="py-1.5 pl-2 pr-2 font-medium">Initiative</th>
          </tr>
        </thead>
        <tbody>
          {#each runs as run (run.id)}
            <tr
              class="border-t border-hairline first:border-t-0 {highlighted ===
              run.id
                ? 'bg-accent-soft'
                : ''}"
              data-run-id={run.id}
            >
              <td class="py-2 pl-2 pr-2">
                <span class="inline-flex items-center gap-0.5">
                  <span class="font-mono text-xs text-primary"
                    >{runLabel(run)}</span
                  >
                  <CopyButton
                    value={runLabel(run)}
                    label="Copy run id"
                    iconOnly
                  />
                </span>
                {#if run.started_at}
                  <p class="text-xs text-tertiary">
                    started <Time value={run.started_at} {now} verb="started" />
                  </p>
                {/if}
              </td>
              <td class="px-2 py-2 {tone(run)}">
                {runStateLabel(
                  run.state,
                )}{#if run.liveness === "stale" && !run.ended_at}<span
                    class="text-warn-text"
                    title="The launcher stopped reporting this run"
                  >
                    · no heartbeat</span
                  >{/if}
              </td>
              <td class="px-2 py-2 text-secondary">
                {run.adapter}{run.model ? ` ${run.model}` : ""}
              </td>
              <td class="px-2 py-2 text-right tabular-nums text-primary">
                {runDuration(run, now) || "—"}
              </td>
              <td class="px-2 py-2 text-secondary">
                {#if run.result_collected}
                  Collected
                {:else if isRunActive(run)}
                  <span class="text-tertiary">—</span>
                {:else}
                  <span
                    class="text-warn-text"
                    title="The launcher has a result nobody read yet"
                    >Not collected</span
                  >
                {/if}
              </td>
              <td class="max-w-[14rem] truncate py-2 pl-2 pr-2">
                {#if run.card_ref}
                  <a
                    class="text-primary hover:underline"
                    href={workspaceHref(taskPath(run.card_ref))}
                    title={titleFromCardRef(run.card_ref, titles)}
                    >{titleFromCardRef(run.card_ref, titles) || run.card_ref}</a
                  >
                {:else}
                  <span class="text-tertiary">—</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </Section>
</div>
