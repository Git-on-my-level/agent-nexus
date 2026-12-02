<script>
  /**
   * The three plain controls of "How I like to be asked": strictness (with
   * an optional date enforcement starts), a link for every approval, and a
   * length cap. Each change hands back a whole new rules object; nothing
   * here sends anything.
   */
  import {
    STRICTNESS,
    approvalLinkRequired,
    enforceFrom,
    enforcesAnything,
    strictness,
    withApprovalLink,
    withEnforceFrom,
    withStrictness,
    withWordCap,
    wordCap,
  } from "$lib/askPolicy.js";

  let { rules, disabled = false, onchange } = $props();

  let mode = $derived(strictness(rules));
  let selected = $derived(STRICTNESS.find((row) => row.value === mode));
  let links = $derived(approvalLinkRequired(rules));
  let words = $derived(wordCap(rules));
  let date = $derived(enforceFrom(rules));
  let dated = $derived(enforcesAnything(rules));
</script>

<div class="space-y-5" data-ask-policy-controls>
  <fieldset class="m-0 min-w-0 border-0 p-0" {disabled}>
    <legend class="mb-1.5 p-0 text-meta font-medium text-fg">How strict</legend>
    <div class="inline-flex rounded-md border border-line bg-bg-soft p-0.5">
      {#each STRICTNESS as option (option.value)}
        <label
          class="relative inline-flex items-center cursor-pointer rounded px-3 py-1.5 text-meta has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-accent-solid max-lg:min-h-11 {mode ===
          option.value
            ? 'bg-panel font-medium text-fg shadow-sm'
            : 'text-fg-muted hover:text-fg'}"
        >
          <input
            type="radio"
            class="sr-only"
            name="ask-policy-strictness"
            value={option.value}
            checked={mode === option.value}
            onchange={() => onchange(withStrictness(rules, option.value))}
          />
          {option.label}
        </label>
      {/each}
    </div>
    <p class="m-0 mt-1.5 text-micro text-fg-muted" aria-live="polite">
      {selected?.help}
    </p>
    {#if dated}
      <label class="mt-3 flex flex-wrap items-center gap-2 text-meta text-fg">
        <span>Start sending asks back on</span>
        <input
          type="date"
          class="ui-input w-auto py-1 max-lg:min-h-11"
          value={date}
          onchange={(event) =>
            onchange(withEnforceFrom(rules, event.currentTarget.value))}
        />
      </label>
      <p class="m-0 mt-1 text-micro text-fg-muted">
        {date
          ? "Enforcement starts on this date in UTC."
          : "Leave empty to enforce now."}
      </p>
    {/if}
  </fieldset>

  <label
    class="flex items-start gap-2.5 text-meta text-fg {disabled
      ? 'opacity-60'
      : ''}"
  >
    <input
      type="checkbox"
      class="mt-0.5"
      checked={links}
      {disabled}
      onchange={(event) =>
        onchange(withApprovalLink(rules, event.currentTarget.checked))}
      data-ask-policy-links
    />
    <span>
      Always require a link for approvals
      <span class="block text-micro text-fg-muted">
        Require a link to what you’re approving when enforcement starts.
      </span>
    </span>
  </label>

  <label
    class="flex flex-wrap items-center gap-2 text-meta text-fg {disabled
      ? 'opacity-60'
      : ''}"
  >
    <span>Keep asks under</span>
    <input
      type="number"
      inputmode="numeric"
      min="0"
      max="10000"
      step="1"
      class="ui-input w-24 py-1 max-lg:min-h-11"
      value={words || ""}
      placeholder="No limit"
      {disabled}
      oninput={(event) =>
        onchange(withWordCap(rules, event.currentTarget.value))}
      data-ask-policy-words
    />
    <span>words</span>
  </label>
</div>
