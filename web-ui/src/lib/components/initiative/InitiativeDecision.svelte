<script>
  import ListRow from "$lib/components/page/ListRow.svelte";
  import { DECISION_KIND_LABELS, decisionDeadline } from "$lib/brief.js";

  /**
   * One open decision on an initiative: title, the recommendation (or first
   * option), and a link into the Inbox thread where it is answered.
   * A host enrollment is answered on Access.
   * @type {{ decision: any, workspaceHref: (path: string) => string, now?: number }}
   */
  let { decision, workspaceHref, now = Date.now() } = $props();

  const kind = $derived(
    DECISION_KIND_LABELS[decision.kind] ?? decision.kind ?? "Ask",
  );
  const due = $derived(decisionDeadline(decision, now));
  const recommended = $derived(
    decision.recommendation?.action ||
      decision.proposals?.[0] ||
      decision.situation ||
      "",
  );
  const otherCount = $derived(
    Math.max(
      0,
      (decision.proposals?.length || 0) - (decision.proposals?.[0] ? 1 : 0),
    ) + (decision.alternatives?.length || 0),
  );
  const detail = $derived(
    [
      recommended,
      otherCount
        ? `${otherCount} other option${otherCount === 1 ? "" : "s"}`
        : "",
    ]
      .filter(Boolean)
      .join(" · "),
  );
  const href = $derived(
    decision.kind === "host"
      ? workspaceHref("/access")
      : workspaceHref(
          `/inbox/${encodeURIComponent(decision.inboxItemId || decision.ref)}`,
        ),
  );
  const openLabel = $derived(
    decision.kind === "host" ? "Review in Access" : "Open in Inbox",
  );
</script>

<ListRow
  {href}
  title={decision.title || decision.ref}
  {detail}
  meta={kind}
  data-decision-ref={decision.ref}
  data-initiative-decision
>
  {#snippet lead()}
    <i class="pg-dot is-warn" aria-hidden="true"></i>
  {/snippet}
  {#snippet tags()}
    {#if due}
      <span data-source={`computed:${due.field}`}>{due.text}</span>
    {/if}
  {/snippet}
  {#snippet trailing()}
    <span class="text-xs font-medium text-accent-text">{openLabel}</span>
  {/snippet}
</ListRow>
