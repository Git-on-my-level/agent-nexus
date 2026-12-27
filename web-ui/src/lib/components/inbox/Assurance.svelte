<script>
  import { externalLink } from "$lib/attentionHost.js";
  import { inboxContext } from "./inboxContext.js";
  let { entry } = $props();
  const { onCorrectAnswer } = inboxContext();
  const answer = $derived(entry.answer?.assurance ? entry.answer : entry);
  const assurance = $derived(answer.assurance);
  const level = $derived(assurance?.level ?? assurance?.kind ?? assurance);
  const canCorrect = $derived(
    (level === "relayed" || level === "witnessed") &&
      (answer.can_correct ??
        (entry.kind !== "proposal" && level === "relayed")),
  );
  const evidence = $derived(
    externalLink(assurance?.evidence_url ?? answer.evidence_url),
  );
</script>

{#if level === "direct" || level === "witnessed" || level === "relayed"}
  <span
    class="badge"
    data-assurance={level}
    class:warning={level === "relayed"}
  >
    {#if level === "direct"}Verified human answer{:else if level === "witnessed"}Witnessed
      relay{:else}Relayed by agent{/if}
    {#if evidence}<a href={evidence} target="_blank" rel="noopener noreferrer"
        >Evidence</a
      >{/if}
    {#if onCorrectAnswer && canCorrect}
      <button
        type="button"
        class="text-btn"
        onclick={() => onCorrectAnswer(entry)}>Correct answer</button
      >
    {/if}
  </span>
{/if}

<style>
  .badge {
    display: inline-flex;
    gap: 0.5em;
    align-items: center;
    border: 1px solid currentColor;
    border-radius: 6px;
    padding: 2px 6px;
    font-size: 12px;
  }
  .warning {
    color: var(--status-warn);
  }
</style>
