<script>
  import { durableForm } from "$lib/actions/durableForm.js";
  import {
    checklistDraftTarget,
    setItemVerdicts,
  } from "$lib/decisionChecklist.js";

  let { items = [], itemId = "" } = $props();
  let chosen = $state({});
  let notes = $state({});

  function draft() {
    return { chosen, notes };
  }

  function restoreDraft(value, reason) {
    if (
      !value ||
      typeof value !== "object" ||
      reason === "privacy" ||
      reason === "confirmed"
    ) {
      chosen = {};
      notes = {};
      return;
    }
    chosen =
      value.chosen && typeof value.chosen === "object"
        ? { ...value.chosen }
        : {};
    notes =
      value.notes && typeof value.notes === "object" ? { ...value.notes } : {};
  }

  $effect(() => {
    const verdicts = items
      .filter((item) => ["approve", "hold", "reject"].includes(chosen[item.id]))
      .map((item) => ({
        id: item.id,
        verdict: chosen[item.id],
        ...(notes[item.id] ? { note: notes[item.id] } : {}),
      }));
    setItemVerdicts(itemId, verdicts.length === items.length ? verdicts : null);
  });

  function acceptRecommended() {
    const next = {};
    for (const item of items) {
      if (["approve", "hold", "reject"].includes(item.recommendation))
        next[item.id] = item.recommendation;
    }
    chosen = next;
  }
</script>

<div
  class="space-y-2"
  data-decision-checklist
  use:durableForm={{
    target: checklistDraftTarget(itemId),
    value: draft(),
    read: draft,
    onRestore: restoreDraft,
  }}
>
  <div class="flex items-center justify-between gap-2">
    <h4 class="font-semibold">Checklist</h4>
    <button type="button" class="ui-prose-link" onclick={acceptRecommended}
      >Accept all recommended</button
    >
  </div>
  {#each items as item (item.id)}
    <div
      class="rounded-md border border-line px-2 py-2"
      data-checklist-item={item.id}
    >
      <p class="font-medium text-fg">{item.label}</p>
      {#if item.summary}<p class="text-fg-muted">{item.summary}</p>{/if}
      {#if item.impact}<p class="text-fg-muted">{item.impact}</p>{/if}
      <div class="mt-1 flex flex-wrap gap-2">
        {#each ["approve", "hold", "reject"] as verdict (verdict)}
          <button
            type="button"
            class={chosen[item.id] === verdict
              ? "ui-btn-secondary"
              : "ui-prose-link"}
            data-checklist-verdict={verdict}
            aria-pressed={chosen[item.id] === verdict}
            onclick={() => (chosen = { ...chosen, [item.id]: verdict })}
            >{verdict}{item.recommendation === verdict
              ? " · recommended"
              : ""}</button
          >
        {/each}
      </div>
      <input
        class="ui-input mt-1"
        aria-label={`Note for ${item.label}`}
        placeholder="Optional note"
        value={notes[item.id] ?? ""}
        oninput={(event) =>
          (notes = { ...notes, [item.id]: event.currentTarget.value })}
      />
    </div>
  {/each}
</div>
