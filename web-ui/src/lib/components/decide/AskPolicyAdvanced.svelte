<script>
  /**
   * Advanced, behind a disclosure: every rule as a sentence and the raw
   * rules JSON. Typing valid JSON updates `draft.rules` so the plain
   * controls follow; invalid JSON stays inline with its error.
   * @type {{ draft: any, sentences: Array<{ key: string, text: string }>, error?: string, disabled?: boolean }}
   */
  import { parseRules } from "$lib/askPolicy.js";

  let {
    draft = $bindable(),
    sentences,
    error = "",
    disabled = false,
  } = $props();

  function rulesTyped(event) {
    const result = parseRules(event.currentTarget.value);
    if (result.rules) draft.rules = result.rules;
  }
</script>

<details class="pg-group group">
  <summary
    class="flex cursor-pointer list-none items-center gap-2 px-4 py-3 text-meta text-fg max-lg:min-h-11 [&::-webkit-details-marker]:hidden"
  >
    <span
      class="text-fg-subtle transition-transform group-open:rotate-90 motion-reduce:transition-none"
      aria-hidden="true">›</span
    >
    <span class="font-medium">Advanced</span>
    <span class="text-tertiary">· all {sentences.length} rules</span>
  </summary>
  <div class="space-y-3 border-t border-hairline px-4 py-3">
    <ul class="m-0 list-disc space-y-1 pl-4 text-meta text-fg">
      {#each sentences as rule (rule.key)}
        <li>{rule.text}</li>
      {/each}
    </ul>
    <label class="block space-y-1">
      <span class="block text-micro font-medium text-secondary"
        >Rules as JSON</span
      >
      <textarea
        class="ui-input min-h-72 font-mono text-mono"
        spellcheck="false"
        aria-invalid={error ? "true" : undefined}
        aria-describedby={error ? "ask-policy-rules-error" : undefined}
        {disabled}
        bind:value={draft.rules_text}
        oninput={rulesTyped}
        data-ask-policy-rules
      ></textarea>
    </label>
    {#if error}
      <p
        id="ask-policy-rules-error"
        class="m-0 text-meta text-danger-text"
        role="alert"
      >
        {error}
      </p>
    {/if}
  </div>
</details>
