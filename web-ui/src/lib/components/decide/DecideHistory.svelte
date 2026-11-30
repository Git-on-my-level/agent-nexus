<script>
  import DecidedForYou from "./DecidedForYou.svelte";
  import LapsedAsks from "./LapsedAsks.svelte";

  let { data, href } = $props();
  let { decidedForYou, lapsedAsks, hasAgentGrants } = $derived(data ?? {});
</script>

{#if decidedForYou?.length}
  <DecidedForYou answers={decidedForYou} {href} />
{/if}

{#if lapsedAsks?.length}
  <LapsedAsks asks={lapsedAsks} />
  {#if hasAgentGrants === false}
    <p class="text-meta text-fg-muted">
      Asks have lapsed. You can give an agent permission to help in
      <a class="ui-prose-link" href={href("/access#hosts")}>Access</a>.
    </p>
  {/if}
{/if}
