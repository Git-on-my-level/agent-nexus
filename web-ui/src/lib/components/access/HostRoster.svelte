<script>
  import HostCard from "$lib/components/access/HostCard.svelte";

  /**
   * Enrolled hosts as one grouped card, one line per machine. A lone host
   * opens by default; with several, each opens on its own so seven machines
   * read as seven lines rather than seven screens of personas.
   */
  let {
    hosts = [],
    countsByHost = new Map(),
    canManage = false,
    now = Date.now(),
    onexclusions = async () => {},
    onrename = async () => {},
    onrevoke = async () => {},
    onshowagents = undefined,
  } = $props();
</script>

{#if hosts.length}
  <div class="pg-card overflow-hidden" data-host-list>
    {#each hosts as host (host.id)}
      <HostCard
        {host}
        agents={host.agents ?? []}
        {canManage}
        initiallyOpen={hosts.length === 1}
        counts={countsByHost.get(host.id) ?? null}
        {now}
        {onexclusions}
        {onrename}
        {onrevoke}
        {onshowagents}
      />
    {/each}
  </div>
{/if}
