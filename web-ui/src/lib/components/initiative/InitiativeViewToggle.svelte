<script>
  /**
   * The Initiatives view switch: Lanes (the swimlane board, where the page
   * lands), By placement and Table. Links, so each view has its own URL.
   * The placement board is a desktop surface: 18rem columns cannot be
   * dragged on a 390px screen, so its link is hidden below 640px.
   *
   * @type {{ view: "lanes" | "board" | "table", href: (view: string) => string }}
   */
  let { view, href } = $props();

  const VIEWS = [
    ["lanes", "Lanes"],
    ["board", "By placement"],
    ["table", "Table"],
  ];
</script>

<nav class="pg-segmented view-toggle ml-auto" aria-label="Initiative view">
  {#each VIEWS as [key, label] (key)}
    <a
      class:hidden={key === "board"}
      href={href(key)}
      aria-current={view === key ? "page" : undefined}
      data-view-lanes={key === "lanes" ? "" : undefined}
      data-initiative-view={key}>{label}</a
    >
  {/each}
</nav>

<style>
  .view-toggle > a {
    display: inline-flex;
    align-items: center;
    height: 24px;
    padding: 0 var(--space-10);
    border-radius: var(--radius-xs);
    font-size: var(--text-sm);
    color: var(--text-secondary);
    text-decoration: none;
  }
  .view-toggle > a.hidden {
    display: none;
  }
  @media (min-width: 640px) {
    .view-toggle > a.hidden {
      display: inline-flex;
    }
  }
  .view-toggle > a:hover {
    color: var(--text-primary);
  }
  .view-toggle > a[aria-current="page"] {
    background: var(--bg-elevated);
    color: var(--text-primary);
    box-shadow: var(--shadow-xs);
  }
</style>
