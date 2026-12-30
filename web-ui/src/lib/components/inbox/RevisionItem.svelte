<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import MarkdownRenderer from "$lib/components/MarkdownRenderer.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import { stampTime } from "$lib/inboxThreadModel.js";

  /**
   * The agent changed its proposal. The decision card always shows the
   * current one; this entry marks when it changed and what the agent said.
   *
   * @type {{ entry: any, now: number, showHost?: boolean, peers?: Map<string, string> | null, organizationSlug?: string, workspaceSlug?: string }}
   */
  let {
    entry,
    now,
    showHost = true,
    peers = null,
    organizationSlug = "",
    workspaceSlug = "",
  } = $props();

  const who = $derived(parseAgentIdentity(entry.actor ?? {}));
  const revision = $derived(Number(entry.proposal_revision) || 0);
</script>

<article class="revision-item" data-component="RevisionItem">
  <div class="byline">
    <span class="revision-mark" aria-hidden="true"><Icon name="run" /></span>
    <span class="byline-who" translate="no" title={who.full}>{who.name}</span>
    {#if showHost && who.host}<span class="byline-host"
        ><HostTag host={who.host} display={who.hostLabel} {peers} /></span
      >{/if}
    <span class="byline-what"
      >revised the proposal{revision > 1 ? ` · revision ${revision}` : ""}</span
    >
    <time datetime={entry.created_at}>{stampTime(entry.created_at, now)}</time>
  </div>
  {#if entry.body}
    <div class="prose">
      <MarkdownRenderer source={entry.body} {organizationSlug} {workspaceSlug} />
    </div>
  {/if}
</article>
