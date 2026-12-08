<script>
  import { page } from "$app/stores";
  import WorkspaceInbox from "$lib/components/inbox/WorkspaceInbox.svelte";
</script>

<WorkspaceInbox threadId={decodeURIComponent($page.params.id ?? "")} />
