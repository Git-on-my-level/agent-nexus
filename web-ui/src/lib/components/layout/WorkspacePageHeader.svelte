<script>
  /**
   * Kept for existing pages: the workspace page header is now the shared
   * `PageHeader` ($lib/components/page/PageHeader.svelte), same props.
   */
  import PageHeader from "$lib/components/page/PageHeader.svelte";

  let props = $props();
</script>

<PageHeader {...props} />
