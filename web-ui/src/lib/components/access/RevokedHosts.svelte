<script>
  import HostCard from "$lib/components/access/HostCard.svelte";

  /** Revoked hosts stay inspectable for audit, folded behind a toggle. */
  let { hosts = [], now = Date.now() } = $props();

  let open = $state(false);
</script>

{#if hosts.length}
  <button
    class="mt-2 text-micro text-fg-muted hover:text-fg max-sm:min-h-11"
    type="button"
    aria-expanded={open}
    onclick={() => (open = !open)}
    >{open
      ? "Hide revoked hosts"
      : `Show ${hosts.length} revoked ${hosts.length === 1 ? "host" : "hosts"}`}</button
  >
  {#if open}
    <div
      class="mt-2 overflow-hidden rounded-md border border-line bg-bg-soft"
      data-revoked-hosts
    >
      {#each hosts as host (host.id)}
        <HostCard
          {host}
          agents={host.agents ?? []}
          initiallyOpen={false}
          {now}
        />
      {/each}
    </div>
  {/if}
{/if}
