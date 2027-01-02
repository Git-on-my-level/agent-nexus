<script>
  import { askVisualPanels } from "$lib/askVisuals.js";
  import DataPanel from "$lib/components/reports/DataPanel.svelte";
  import { provideReportFocus } from "$lib/reportFocus.svelte.js";

  /**
   * Report panels an agent attached to its ask. They share one focus scope,
   * so pinning an entity highlights it across this ask's panels only.
   *
   * @type {{ visuals: any[], now?: number }}
   */
  let { visuals, now = Date.now() } = $props();
  provideReportFocus();

  // A thread refresh brings equal data in new objects. Compare by content, so
  // it doesn't redraw the charts or drop a table's sort order.
  const content = $derived(JSON.stringify(visuals ?? []));
  const shown = $derived(askVisualPanels(JSON.parse(content)));
</script>

<div class="ask-visuals" data-ask-visuals>
  {#each shown.panels as { panel, quietMeta } (panel.id)}
    <DataPanel {panel} {now} sharedProvenance={quietMeta} />
  {/each}
  {#if shown.hidden}
    <p class="ask-visuals-note" role="note">
      {shown.hidden === 1
        ? "1 visual could not be shown."
        : `${shown.hidden} visuals could not be shown.`}
    </p>
  {/if}
</div>

<style>
  .ask-visuals {
    container-type: inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-10);
    margin-top: var(--space-12);
    min-width: 0;
  }
  .ask-visuals-note {
    color: var(--text-tertiary);
    font-size: var(--text-xs);
  }
</style>
