<script>
  import WorkspaceListFilters from "$lib/components/WorkspaceListFilters.svelte";
  import { label, PHASES } from "$lib/work/presentation.js";

  /**
   * The Initiatives filters, behind the shared Filters disclosure. Every
   * control applies as it is set; the URL holds the state.
   * @type {{
   *   filters: Record<string, string>,
   *   initiativesOnly: boolean,
   *   activeCount: number,
   *   openWhenFiltered: boolean,
   *   onSet: (key: string, value: string) => void,
   *   onSetMany: (changes: Record<string, string>) => void,
   *   onClear: () => void,
   * }}
   */
  let {
    filters,
    initiativesOnly,
    activeCount,
    openWhenFiltered,
    onSet,
    onSetMany,
    onClear,
  } = $props();

  const SOURCES = [
    ["nexus", "Nexus"],
    ["github", "GitHub"],
    ["multica", "Multica"],
    ["git", "Git"],
    ["other", "Other"],
  ];
</script>

<WorkspaceListFilters
  {activeCount}
  toggleTestId="tasks-filters-toggle"
  panelTestId="tasks-filter-panel"
  {openWhenFiltered}
  onclear={onClear}
>
  {#snippet children()}
    <div class="flex items-end gap-2">
      <label class="ui-label mb-0" for="task-filter-source">Source</label>
      <select
        id="task-filter-source"
        class="ui-input w-auto"
        value={filters.source}
        onchange={(event) => onSet("source", event.currentTarget.value)}
      >
        <option value="">All sources</option>
        {#each SOURCES as [value, title]}<option {value}>{title}</option>{/each}
      </select>
    </div>
    <div class="flex items-end gap-2">
      <label class="ui-label mb-0" for="task-filter-phase">Status</label>
      <select
        id="task-filter-phase"
        class="ui-input w-auto"
        value={filters.phase}
        onchange={(event) => onSet("phase", event.currentTarget.value)}
      >
        <option value="">All statuses</option>
        {#each PHASES as phase}<option value={phase}>{label(phase)}</option
          >{/each}
      </select>
    </div>
    <!--
      Initiatives, as a filter rather than a second view. Overview selects
      its cards by the `initiatives` board role; this reuses that selection,
      so "the initiatives" means one thing in the product.
    -->
    <div class="flex items-end gap-2">
      <label class="ui-label mb-0" for="task-filter-initiatives"
        >Initiatives</label
      >
      <select
        id="task-filter-initiatives"
        class="ui-input w-auto"
        value={initiativesOnly ? "1" : ""}
        onchange={(event) => onSet("initiatives", event.currentTarget.value)}
      >
        <option value="">All initiatives</option>
        <option value="1">Initiatives only</option>
      </select>
    </div>
    <div class="flex items-end gap-2">
      <label class="ui-label mb-0" for="task-filter-freshness">Freshness</label>
      <select
        id="task-filter-freshness"
        class="ui-input w-auto"
        value={filters.freshness}
        onchange={(event) => onSet("freshness", event.currentTarget.value)}
      >
        <option value="">Any freshness</option>
        <option value="fresh">Checked recently</option>
        <option value="stale">Not checked lately</option>
        <option value="error">Read failing</option>
        <option value="unknown">Never checked</option>
      </select>
    </div>
    <!-- The two free-text filters apply on Enter or on leaving the field,
         like every other control here. A form so Enter still means "that
         one". -->
    <form
      class="flex flex-wrap items-end gap-2"
      onsubmit={(event) => {
        event.preventDefault();
        const data = new FormData(event.currentTarget);
        onSetMany({
          project_ref: String(data.get("project_ref") || "").trim(),
          owner: String(data.get("owner") || "").trim(),
        });
      }}
    >
      <div class="flex items-end gap-2">
        <label class="ui-label mb-0" for="task-filter-project-ref"
          >Project reference</label
        >
        <input
          id="task-filter-project-ref"
          name="project_ref"
          class="ui-input w-auto"
          value={filters.project_ref}
          placeholder="project:name"
          onchange={(event) =>
            onSet("project_ref", event.currentTarget.value.trim())}
        />
      </div>
      <div class="flex items-end gap-2">
        <label class="ui-label mb-0" for="task-filter-owner">Owner</label>
        <input
          id="task-filter-owner"
          name="owner"
          class="ui-input w-auto"
          value={filters.owner}
          placeholder="Owner identifier"
          onchange={(event) => onSet("owner", event.currentTarget.value.trim())}
        />
      </div>
    </form>
  {/snippet}
</WorkspaceListFilters>
