<script>
  /**
   * Someone saved "How I like to be asked" while the reader was editing.
   * The reader's text is never replaced: this shows the version now in use
   * beside what the reader's edits would change, so they can merge by hand
   * and save again from the new version.
   */
  import {
    actorRegistry,
    lookupActorDisplayName,
    principalRegistry,
  } from "$lib/actorSession";
  import { copyText } from "$lib/clipboard.js";
  import Time from "$lib/time/Time.svelte";
  import { notesChanged, notesDiff, rulesDiff } from "$lib/askPolicyDiff.js";
  import { parseRules } from "$lib/askPolicy.js";

  let { latest, draft, ondone } = $props();

  let copied = $state(false);
  let mine = $derived(parseRules(draft?.rules_text).rules ?? draft?.rules);
  let changes = $derived(rulesDiff(latest?.rules, mine));
  let notes = $derived(
    notesDiff(latest?.notes_md ?? "", draft?.notes_md ?? ""),
  );
  let by = $derived(
    latest?.decided_by || latest?.created_by
      ? lookupActorDisplayName(
          latest.decided_by || latest.created_by,
          $actorRegistry,
          $principalRegistry,
        )
      : "",
  );

  async function copyTheirs() {
    copied = await copyText(latest?.notes_md ?? "");
  }
</script>

<section
  class="space-y-3 rounded-md border border-line bg-warn-soft px-4 py-3 text-meta"
  aria-labelledby="ask-policy-conflict"
  data-ask-policy-conflict
>
  <div class="space-y-1">
    <h2 id="ask-policy-conflict" class="m-0 text-meta font-semibold text-fg">
      Version {latest.version} is in use now
    </h2>
    <p class="m-0 text-fg-muted">
      {#if by}Saved by {by}{/if}
      <Time value={latest.decided_at || latest.created_at} />. Your edits are
      still here. Merge anything of theirs you want to keep, then save.
    </p>
  </div>
  {#if changes.length}
    <div>
      <p class="ui-label">Saving yours would change</p>
      <ul class="m-0 list-disc space-y-1 pl-4 text-fg">
        {#each changes as change (change.key)}
          <li class="[overflow-wrap:anywhere]">
            {change.kind === "removed"
              ? `Drop: ${change.before}`
              : change.after}
          </li>
        {/each}
      </ul>
    </div>
  {/if}
  {#if notesChanged(notes)}
    <div>
      <p class="ui-label">Their notes, and yours</p>
      <div
        class="max-h-64 overflow-auto rounded-md border border-line-subtle bg-bg-soft py-1.5"
      >
        {#each notes as line, index (index)}
          <p
            class="m-0 whitespace-pre-wrap px-3 [overflow-wrap:anywhere] {line.type ===
            'add'
              ? 'bg-ok-soft text-fg'
              : line.type === 'del'
                ? 'text-fg-muted line-through decoration-fg-subtle'
                : 'text-fg-muted'}"
          >
            <span class="sr-only"
              >{line.type === "add"
                ? "Only in yours: "
                : line.type === "del"
                  ? "Only in theirs: "
                  : ""}</span
            >{line.text || " "}
          </p>
        {/each}
      </div>
    </div>
  {/if}
  <div class="flex flex-wrap gap-2">
    <button
      type="button"
      class="ui-btn-secondary max-lg:min-h-11"
      onclick={copyTheirs}>{copied ? "Copied" : "Copy their notes"}</button
    >
    <button
      type="button"
      class="ui-btn-secondary max-lg:min-h-11"
      onclick={() => ondone?.()}>Done reviewing</button
    >
  </div>
</section>
