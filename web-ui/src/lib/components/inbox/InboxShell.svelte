<script>
  import DeskInbox from "./DeskInbox.svelte";
  import { readable } from "svelte/store";
  import { durableDraft } from "$lib/actions/durableDraft.js";
  let { store, links = {}, me } = $props();
  const host = $derived({
    me,
    primaryNav: Array.isArray(links.nav) ? links.nav : [],
    navItems: Array.isArray(links.more) ? links.more : [],
    signOut: typeof links.signOut === "function" ? links.signOut : null,
  });
  const session = $derived({
    store,
    actions: store.actions,
    links: { ...links, externalOnly: true },
    durableDraft(node, target) {
      const scope = store.workspace(store.selectedRow?.workspaceKey)?.scope;
      if (scope)
        return durableDraft(node, target, {
          scopeStore: readable(scope),
          usable: (value) => value === scope && !store.disposed,
        });
    },
    recover: () => store.actions.recover(),
  });
</script>

{#key store}
  <DeskInbox {host} {session} />
{/key}
