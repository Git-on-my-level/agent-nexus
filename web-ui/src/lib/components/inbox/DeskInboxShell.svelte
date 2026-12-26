<script>
  import DeskInbox from "./DeskInbox.svelte";
  let { host } = $props();
</script>

{#key host.principalKey}
  <DeskInbox {host} />
{/key}
