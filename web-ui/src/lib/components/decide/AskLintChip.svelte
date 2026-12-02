<script module>
  let instances = 0;
</script>

<script>
  /**
   * How a filed ask measured up to "How I like to be asked": a quiet chip
   * ("3 policy warnings") that opens the findings in plain words, the
   * filer's own explanations beside them, and an information-only note
   * when the reader skipped something similar. Nothing renders for an ask
   * without findings. `compact` is the static chip for a list row, which
   * is itself a link.
   */
  import { findingRows, lintChip } from "$lib/askLint.js";
  import SignalBadge from "$lib/components/work/SignalBadge.svelte";

  let {
    lint = null,
    whyDifferent = "",
    lintWaivers = [],
    compact = false,
    /** `(path) => href` for the workspace in view. */
    href = null,
    /** Stable per decision, so the toggle names its panel. */
    id = "",
  } = $props();

  const instance = ++instances;
  let open = $state(false);
  let chip = $derived(lintChip(lint));
  let rows = $derived(findingRows(lint, { whyDifferent, lintWaivers }));
  let warnings = $derived(rows.filter((row) => !row.skipped));
  let skipped = $derived(rows.some((row) => row.skipped));
  let panelId = $derived(
    `ask-lint-${String(id || instance).replace(/[^\w-]/g, "-")}`,
  );
  const refHref = (ref) => href?.(`/r/${encodeURIComponent(ref)}`) ?? "";
</script>

{#if chip}
  {#if compact}
    <SignalBadge tone={chip.tone} class="shrink-0"
      ><span data-source="computed:decisions.lint">{chip.label}</span
      ></SignalBadge
    >
  {:else}
    <div class="min-w-0" data-ask-lint>
      <button
        type="button"
        class="inline-flex min-h-8 items-center gap-1.5 rounded-md px-1.5 text-micro text-fg-muted hover:bg-panel-hover hover:text-fg max-lg:min-h-11 -ml-1.5"
        aria-expanded={open}
        aria-controls={panelId}
        data-ask-lint-toggle
        onclick={() => (open = !open)}
      >
        <span
          class="h-1.5 w-1.5 shrink-0 rounded-full {chip.tone === 'warn'
            ? 'bg-warn'
            : 'bg-fg-subtle'}"
          aria-hidden="true"
        ></span>
        <span data-source="computed:decisions.lint">{chip.label}</span>
        <span
          class="text-fg-subtle transition-transform motion-reduce:transition-none {open
            ? 'rotate-90'
            : ''}"
          aria-hidden="true">›</span
        >
      </button>
      {#if open}
        <div
          id={panelId}
          class="mt-1 space-y-2 rounded-md border border-line-subtle bg-bg-soft px-3 py-2.5 text-meta"
          data-ask-lint-panel
        >
          {#if warnings.length}
            <ul class="m-0 list-none space-y-1.5 p-0">
              {#each warnings as row, index (`${row.code}-${index}`)}
                {@const refs = [...new Set(row.refs)]}
                <li class="flex gap-2" data-ask-lint-finding={row.code}>
                  <span
                    class="mt-[0.45rem] h-1 w-1 shrink-0 rounded-full {row.info
                      ? 'bg-fg-subtle'
                      : 'bg-warn'}"
                    aria-hidden="true"
                  ></span>
                  <span class="min-w-0 flex-1 [overflow-wrap:anywhere]">
                    <span class={row.info ? "text-fg-muted" : "text-fg"}
                      >{row.text}</span
                    >
                    {#if row.explained}
                      <span class="text-micro text-fg-muted">
                        · filer explained</span
                      >
                    {/if}
                    {#if row.note}
                      <span class="block text-micro text-fg-muted"
                        >Filer’s reason: “{row.note}”</span
                      >
                    {/if}
                    {#if refs.length && href}
                      <span class="block text-micro text-fg-muted">
                        {#each refs as ref, n (ref)}
                          {n ? " · " : ""}<a
                            class="ui-prose-link"
                            href={refHref(ref)}
                            >{refs.length > 1
                              ? `Similar ask ${n + 1}`
                              : "The similar ask"}</a
                          >
                        {/each}
                      </span>
                    {/if}
                  </span>
                </li>
              {/each}
            </ul>
          {/if}
          {#if whyDifferent}
            <p
              class="m-0 text-fg [overflow-wrap:anywhere]"
              data-ask-why-different
            >
              <span class="font-medium">Filer says what changed:</span>
              {whyDifferent}
            </p>
          {/if}
          {#if skipped}
            <p class="m-0 text-fg-muted" data-ask-lint-skipped>
              You recently skipped a similar ask.
            </p>
          {/if}
          {#if href}
            <p class="m-0 text-micro text-fg-muted">
              Checked when it was filed{lint?.policyVersion
                ? `, against version ${lint.policyVersion}`
                : ""}.
              <a class="ui-prose-link" href={href("/decide/preferences")}
                >How I like to be asked</a
              >
            </p>
          {/if}
        </div>
      {/if}
    </div>
  {/if}
{/if}
