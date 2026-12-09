<script>
  import HostCard from "$lib/components/access/HostCard.svelte";
  import Fold from "$lib/components/page/Fold.svelte";

  /** Revoked hosts stay inspectable for audit, folded behind one quiet row. */
  let { hosts = [], now = Date.now() } = $props();

  let open = $state(false);
</script>

{#if hosts.length}
  <div class="mt-2">
    <Fold
      bind:open
      label={`Show ${hosts.length} revoked ${hosts.length === 1 ? "host" : "hosts"}`}
      hideLabel="Hide revoked hosts"
    >
      <div class="pg-card mt-1 overflow-hidden opacity-90" data-revoked-hosts>
        {#each hosts as host (host.id)}
          <HostCard
            {host}
            agents={host.agents ?? []}
            initiallyOpen={false}
            {now}
          />
        {/each}
      </div>
    </Fold>
  </div>
{/if}
