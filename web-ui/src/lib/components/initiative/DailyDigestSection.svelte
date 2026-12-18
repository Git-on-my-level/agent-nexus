<script>
  /**
   * Cards awaiting an owner (the brief's daily digest), under the Lanes
   * board. They are not initiatives yet, so they read here rather than as
   * lanes. Reads the brief the board already mounted; nothing of its own.
   *
   * @type {{ href: (row: { id: string }) => string }}
   */
  import { briefStore } from "$lib/briefStore.js";
  import { collectionFromDailyDigest } from "$lib/collection.js";
  import CollectionTable from "$lib/components/collection/CollectionTable.svelte";

  let { href } = $props();
  const store = briefStore();
  let digest = $derived(
    collectionFromDailyDigest($store.data?.dailyDigest, { href }),
  );
</script>

{#if digest.counts.digest}
  <section data-source="computed:daily_digest" aria-label="Daily digest">
    <h2 class="pg-section-head pg-section-label">
      Needs an owner's look<span class="pg-section-count"
        >({digest.counts.digest})</span
      >
    </h2>
    <CollectionTable collection={digest} filters={false} label="daily digest" />
  </section>
{/if}
