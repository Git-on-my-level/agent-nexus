<script>
  import { promotePreview } from "$lib/promoteRulingSubmit.js";

  /**
   * The scannable preview above "Make standing ruling", shared by the Inbox
   * modal and the Decide panel: exact scope, what the rule automates in
   * plain words, and which standing ruling it replaces (if any).
   *
   * `check` is the supersede lookup (`loadSupersededRuling`): `loading`,
   * `found` (with the ruling it replaces), `none`, `partial` (a capped page
   * without a match) or `unavailable`. Only `none` claims nothing is
   * replaced; the others say so plainly, so the line never hangs.
   *
   * @type {{
   *   draft: import("$lib/promoteRuling.js").PromoteDraft,
   *   workspace?: string,
   *   requester?: string,
   *   check?: import("$lib/promoteRulingSubmit.js").SupersedeCheck,
   * }}
   */
  let {
    draft,
    workspace = "",
    requester = "",
    check = { status: "unavailable" },
  } = $props();

  const preview = $derived(
    promotePreview(draft, {
      workspace,
      requester,
      existing: check?.status === "found" ? check.ruling : null,
    }),
  );
  const status = $derived(check?.status ?? "unavailable");
</script>

<section
  class="promote-preview"
  aria-label="What this ruling does"
  data-promote-preview
>
  <dl class="promote-preview-scope">
    {#each preview.scope as item (item.label)}
      <div>
        <dt>{item.label}</dt>
        <dd translate={item.label === "Workspace" ? "no" : undefined}>
          {item.value}
        </dd>
      </div>
    {/each}
  </dl>
  <p class="promote-preview-summary" data-promote-summary>
    {preview.summary}
  </p>
  <p
    class="promote-preview-supersedes"
    class:is-replacing={Boolean(preview.supersedes)}
    data-promote-supersedes={status}
    aria-busy={status === "loading" ? "true" : undefined}
  >
    {#if status === "found" && preview.supersedes}
      {preview.supersedes.text}
    {:else if status === "none"}
      No standing ruling covers this question yet.
    {:else if status === "loading"}
      Checking for an existing standing ruling…
    {:else if status === "partial"}
      Couldn’t check every standing ruling, so an older one may be replaced.
    {:else}
      Couldn’t check existing standing rulings.
    {/if}
  </p>
</section>

<style>
  .promote-preview {
    display: grid;
    gap: var(--space-6, 6px);
    padding: var(--space-10, 10px) var(--space-12, 12px);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md, 8px);
    background: var(--bg-sunken);
    font-size: var(--text-sm, 13px);
    line-height: var(--leading-snug, 1.4);
  }
  .promote-preview-scope {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-4, 4px) var(--space-16, 16px);
    margin: 0;
  }
  .promote-preview-scope div {
    display: flex;
    gap: var(--space-6, 6px);
    min-width: 0;
  }
  .promote-preview-scope dt {
    color: var(--text-tertiary);
  }
  .promote-preview-scope dd {
    margin: 0;
    color: var(--text-primary);
    font-weight: var(--weight-medium, 500);
    overflow-wrap: anywhere;
  }
  .promote-preview-summary {
    margin: 0;
    color: var(--text-primary);
  }
  .promote-preview-supersedes {
    margin: 0;
    color: var(--text-tertiary);
    font-size: var(--text-xs, 12px);
  }
  .promote-preview-supersedes.is-replacing {
    color: var(--text-secondary);
  }
</style>
