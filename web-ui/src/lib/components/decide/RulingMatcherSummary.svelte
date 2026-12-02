<script>
  /**
   * A ruling's matcher in plain words: the sentence that says which asks it
   * covers and what it does to them, and (when given) the frozen preview of
   * what it would have matched in recent history. Shared by a pending
   * ruling in Decide and the Standing rulings list.
   */
  import { formatTime } from "$lib/time/format.js";
  import {
    actsForYou,
    effectLabel,
    isShadow,
    matcherSentence,
    previewSummary,
  } from "$lib/rulingMatcher.js";
  import SignalBadge from "$lib/components/work/SignalBadge.svelte";

  let {
    matcher,
    preview = null,
    /** Show the preview open, as Decide does for a pending ruling. */
    previewOpen = false,
    showMode = true,
  } = $props();

  let sentence = $derived(matcherSentence(matcher));
  let summary = $derived(previewSummary(preview));
  let ends = $derived(
    matcher?.expires_at
      ? formatTime(matcher.expires_at, { style: "date" })
      : "",
  );
</script>

{#if sentence}
  <div class="space-y-2" data-ruling-matcher>
    <p
      class="m-0 text-meta text-fg [overflow-wrap:anywhere]"
      data-matcher-sentence
    >
      {sentence}
    </p>
    <p
      class="m-0 flex flex-wrap items-center gap-x-2 gap-y-1 text-micro text-fg-muted"
    >
      {#if showMode}
        <SignalBadge tone={isShadow(matcher) ? "neutral" : "ok"}
          >{isShadow(matcher) ? "Shadow" : "Live"}</SignalBadge
        >
      {/if}
      <span>{effectLabel(matcher)}</span>
      {#if actsForYou(matcher)}
        <span aria-hidden="true">·</span>
        <span>acts without asking you</span>
      {/if}
      {#if ends}
        <span aria-hidden="true">·</span>
        <span>ends {ends}</span>
      {/if}
    </p>
    {#if summary}
      {#snippet body()}
        <div class="space-y-1 text-meta">
          <p class="m-0 text-fg">{summary.headline}</p>
          {#if summary.outcomes}
            <p class="m-0 text-fg-muted">{summary.outcomes}.</p>
          {/if}
          {#if summary.agreement}
            <p class="m-0 text-fg-muted">{summary.agreement}</p>
          {/if}
          <p class="m-0 text-fg-muted">{summary.openNow}</p>
          {#if summary.examples.length}
            <ul class="m-0 list-disc space-y-0.5 pl-4 text-fg-muted">
              {#each summary.examples as example, index (index)}
                <li class="[overflow-wrap:anywhere]">{example}</li>
              {/each}
            </ul>
          {/if}
        </div>
      {/snippet}
      {#if previewOpen}
        <div
          class="rounded-md border border-line-subtle bg-bg-soft px-3 py-2.5"
          data-matcher-preview
        >
          <p class="ui-label">Preview from the proposer’s recent asks</p>
          {@render body()}
        </div>
      {:else}
        <details class="text-meta" data-matcher-preview>
          <summary class="cursor-pointer text-micro text-fg-muted hover:text-fg"
            >What it matched before it was confirmed</summary
          >
          <div class="mt-1.5">{@render body()}</div>
        </details>
      {/if}
    {/if}
  </div>
{/if}
