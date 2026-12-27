<script>
  import DataPanel from "./DataPanel.svelte";
  import { PANEL_FIT_WIDTH } from "./panelFit.js";
  import {
    createAutoGrid,
    gridPlacement,
    layoutPanelIds,
    layoutHasVisiblePanels,
  } from "./reportLayout.js";

  let { report, now = Date.now() } = $props();
  let panels = $derived(
    new Map(report.panels.map((panel) => [panel.id, panel])),
  );
  let placed = $derived(layoutPanelIds(report.layout));
  const autoGrid = createAutoGrid();
  let remainder = $derived(
    autoGrid(report.panels.filter((panel) => !placed.has(panel.id))),
  );
</script>

{#snippet layout(node)}
  {#if node.type === "panel"}
    {@const panel = panels.get(node.panel_id)}
    {#if panel}<DataPanel {panel} {now} sources={report.sources} />{/if}
  {:else if node.type === "grid"}
    {@const children = node.children.filter((child) =>
      layoutHasVisiblePanels(child, panels),
    )}
    {@const grid = gridPlacement(node, children, panels)}
    <div
      class="placement"
      class:authored={grid.authored}
      style:--minimum={PANEL_FIT_WIDTH[grid.tier] + "px"}
      style:--columns={grid.columns}
    >
      {#each children as child, i}
        {@const cell = grid.cells[i]}
        <div class={cell.spanClass} class:full={cell.full}>
          {@render layout(child)}
        </div>
      {/each}
    </div>
  {:else if node.type === "disclosure"}
    <details open={node.open}>
      <summary>{node.title}</summary>
      {#each node.children as child}{@render layout(child)}{/each}
    </details>
  {:else if node.type === "tabs"}
    <!-- Keep every view readable in the static snapshot. -->
    {#each node.items as item}
      <section>
        <h3>{item.label}</h3>
        {#each item.children as child}{@render layout(child)}{/each}
      </section>
    {/each}
  {:else}
    <section>
      {#if node.title}<h3>{node.title}</h3>{/if}
      {#if node.description}<p>{node.description}</p>{/if}
      {#each node.children as child}{@render layout(child)}{/each}
    </section>
  {/if}
{/snippet}

<section aria-label="Snapshot report">
  {#if report.title}<h2 class="text-xl font-semibold">{report.title}</h2>{/if}
  {#if report.summary}<p>{report.summary}</p>{/if}
  {#if report.layout}{@render layout(report.layout)}{/if}
  {#if remainder.children.length}{@render layout(remainder)}{/if}
  {#if !report.panels.length}<p>No panels available</p>{/if}
</section>

<style>
  section {
    container-type: inline-size;
  }
  section,
  .placement {
    display: grid;
    gap: 12px;
    min-width: 0;
    overflow-wrap: anywhere;
    grid-template-columns: minmax(0, 1fr);
  }
  .placement {
    grid-template-columns: repeat(
      auto-fit,
      minmax(
        min(
          100%,
          max(var(--minimum), calc((100% + 12px) / var(--columns) - 12px))
        ),
        1fr
      )
    );
  }
  .placement > div {
    min-width: 0;
  }
  .full {
    grid-column: 1 / -1;
  }
  .authored {
    grid-template-columns: minmax(0, 1fr);
  }
  @container (min-width: 761px) {
    .authored {
      grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
    }
    .layout-span-2 {
      grid-column: span 2;
    }
    .layout-span-3 {
      grid-column: span 3;
    }
    .layout-span-4 {
      grid-column: span 4;
    }
  }
</style>
