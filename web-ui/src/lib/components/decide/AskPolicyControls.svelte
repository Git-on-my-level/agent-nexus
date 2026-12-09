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

<div class="pg-group" data-ask-policy-controls>
  <fieldset class="pg-group-row strict-row" {disabled}>
    <legend class="sr-only">How strict</legend>
    <span class="pg-group-label" aria-hidden="true">
      How strict
      <small aria-live="polite">{selected?.help}</small>
    </span>
    <span class="pg-group-control strict-track">
      {#each STRICTNESS as option (option.value)}
        <label
          class="strict-option max-lg:min-h-11"
          class:is-on={mode === option.value}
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
    </span>
  </fieldset>
  {#if dated}
    <label class="pg-group-row" class:is-disabled={disabled}>
      <span class="pg-group-label">
        Start sending asks back on
        <small>
          {date
            ? "Enforcement starts on this date in UTC."
            : "Leave empty to enforce now."}
        </small>
      </span>
      <span class="pg-group-control">
        <input
          type="date"
          class="ui-input w-auto py-1 max-lg:min-h-11"
          value={date}
          {disabled}
          onchange={(event) =>
            onchange(withEnforceFrom(rules, event.currentTarget.value))}
        />
      </span>
    </label>
  {/if}

  <label class="pg-group-row" class:is-disabled={disabled}>
    <span class="pg-group-label">
      Always require a link for approvals
      <small>
        Require a link to what you’re approving when enforcement starts.
      </small>
    </span>
    <span class="pg-group-control">
      <input
        type="checkbox"
        checked={links}
        {disabled}
        onchange={(event) =>
          onchange(withApprovalLink(rules, event.currentTarget.checked))}
        data-ask-policy-links
      />
    </span>
  </label>

  <label class="pg-group-row" class:is-disabled={disabled}>
    <span class="pg-group-label">Keep asks under</span>
    <span class="pg-group-control">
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
    </span>
  </label>
</div>

<style>
  .strict-row {
    margin: 0;
    min-width: 0;
    border: 0;
    flex-wrap: wrap;
  }
  .strict-track {
    padding: 2px;
    gap: 2px;
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
  }
  .strict-option {
    display: inline-flex;
    align-items: center;
    height: 26px;
    padding: 0 var(--space-10);
    border-radius: var(--radius-xs);
    color: var(--text-secondary);
    cursor: pointer;
  }
  .strict-option:hover {
    color: var(--text-primary);
  }
  .strict-option.is-on {
    background: var(--bg-elevated);
    color: var(--text-primary);
    font-weight: var(--weight-medium);
    box-shadow: var(--shadow-xs);
  }
  .strict-option:has(:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 0;
  }
  .is-disabled {
    opacity: 0.6;
  }
</style>
