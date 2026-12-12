<script>
  import { onMount, tick } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { get } from "svelte/store";

  import {
    agentPath,
    agentRowModel,
    groupAgentsByState,
    isActiveAgentState,
    listedAgents,
    matchesAgentFilter,
    pageGroups,
    quietAgentsByMachine,
    rosterSummary,
    taskPath,
  } from "$lib/agentPresence.js";
  import {
    ambiguousNames,
    compactHostLabels,
    parseAgentIdentity,
  } from "$lib/agentIdentity.js";
  import {
    agentRoster,
    refreshAgentRoster,
    startAgentRoster,
  } from "$lib/agentRoster.js";
  import {
    agentShortcutAction,
    agentShortcutList,
  } from "$lib/agentShortcuts.js";
  import { isTextEntryTarget, otherDialogOpen } from "$lib/keyboardTarget.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import AgentRosterRow from "$lib/components/agents/AgentRosterRow.svelte";
  import MachineStrip from "$lib/components/agents/MachineStrip.svelte";
  import KeyboardShortcutsDialog from "$lib/components/KeyboardShortcutsDialog.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Fold from "$lib/components/page/Fold.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import ConnectAgent from "$lib/components/access/ConnectAgent.svelte";
  import SkeletonList from "$lib/components/state/SkeletonList.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  /** Quiet rows render this many at a time. */
  const QUIET_PAGE = 50;

  let workspaceSlug = $derived($page.params.workspace);
  let cliBaseUrl = $derived($page.data?.workspace?.cliBaseUrl ?? "");
  let cliInstallCommand = $derived(
    $page.data?.workspace?.cliInstallCommand ?? "",
  );
  let workspaceLabel = $derived(
    $page.data?.workspace?.label || $page.params.workspace || "",
  );
  let workspaceHref = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );

  let now = $state(Date.now());
  let helpOpen = $state(false);
  let selectedHandle = $state("");
  let retrying = $state(false);
  /** "active" leads with waiting, working and idle; "all" lists every row. */
  let view = $state("active");
  let query = $state("");
  let machine = $state("");
  let quietOpen = $state(false);
  let quietLimit = $state(QUIET_PAGE);
  let searchInput = $state(null);

  let roster = $derived(
    $agentRoster.workspace === workspaceSlug ? $agentRoster : null,
  );
  let agents = $derived(roster?.agents ?? []);
  let listed = $derived(listedAgents(agents));
  let peers = $derived(compactHostLabels(listed.map(hostIdentity)));
  let machineAgent = $derived(
    machine ? listed.find((a) => a.host_id === machine) : null,
  );
  let summary = $derived(rosterSummary(agents));
  let activeTotal = $derived(
    summary.waiting_on_human + summary.working + summary.idle,
  );
  let quietTotal = $derived(summary.stale + summary.offline + summary.inactive);
  let filtering = $derived(Boolean(query.trim() || machine));
  let matched = $derived(
    listed.filter((agent) =>
      matchesAgentFilter(agent, { q: query, host: machine }),
    ),
  );
  let ambiguous = $derived(ambiguousNames(matched.map(hostIdentity)));
  /** Waiting, working and idle as sections; the quiet tail folds below. */
  let groups = $derived(
    groupAgentsByState(matched).filter((group) =>
      isActiveAgentState(group.key),
    ),
  );
  let quietPage = $derived(
    pageGroups(quietAgentsByMachine(matched), quietLimit),
  );
  // "All" and an active filter show the tail unfolded: a filter that hid
  // its own matches behind a fold would read as "no results".
  let quietShown = $derived(view === "all" || filtering || quietOpen);
  let rowModel = $derived((agent) =>
    agentRowModel(agent, { now, loadedAt: roster?.loadedAt || now }),
  );
  /** Rows j/k walk, in screen order. */
  let rows = $derived([
    ...groups.flatMap((group) => group.agents),
    ...(quietShown ? quietPage.groups.flatMap((group) => group.agents) : []),
  ]);
  let selectedIndex = $derived(
    rows.findIndex((agent) => agent.handle === selectedHandle),
  );
  let loading = $derived(!roster || roster.status === "idle");
  let failed = $derived(roster?.status === "error" && agents.length === 0);

  function hostIdentity(agent) {
    return { ...agent, display: agent.display_name, host: agent.host_slug };
  }

  function strongHost(agent) {
    return ambiguous.has(
      parseAgentIdentity(hostIdentity(agent)).name.toLowerCase(),
    );
  }

  async function retry() {
    retrying = true;
    try {
      await refreshAgentRoster();
    } finally {
      retrying = false;
    }
  }

  function rowHref(agent) {
    return workspaceHref(agentPath(agent));
  }

  async function move(step) {
    if (!rows.length) return;
    const index =
      selectedIndex < 0
        ? step > 0
          ? 0
          : rows.length - 1
        : Math.min(rows.length - 1, Math.max(0, selectedIndex + step));
    selectedHandle = rows[index].handle;
    await tick();
    document
      .querySelector(`[data-agent-row="${CSS.escape(selectedHandle)}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }

  function handleKeydown(event) {
    if (
      event.key === "/" &&
      !event.defaultPrevented &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.altKey &&
      !helpOpen &&
      !isTextEntryTarget(event.target)
    ) {
      event.preventDefault();
      searchInput?.focus();
      return;
    }
    const action = agentShortcutAction(event, {
      helpOpen,
      modalOpen: !helpOpen && otherDialogOpen(),
    });
    if (!action) return;
    const agent = rows[selectedIndex] ?? null;
    const model = agent ? rowModel(agent) : null;
    switch (action.type) {
      case "help":
        helpOpen = true;
        break;
      case "close-help":
        helpOpen = false;
        break;
      case "next":
        void move(1);
        break;
      case "previous":
        void move(-1);
        break;
      case "open":
        if (!agent) return;
        void goto(rowHref(agent));
        break;
      case "inbox":
        if (!model?.ask) return;
        void goto(workspaceHref(model.ask.href));
        break;
      case "task":
        if (!model?.task?.ref) return;
        void goto(workspaceHref(taskPath(model.task.ref)));
        break;
      default:
        return;
    }
    event.preventDefault();
  }

  function searchKeydown(event) {
    if (event.key !== "Escape") return;
    if (query) query = "";
    else event.currentTarget.blur();
    event.preventDefault();
  }

  onMount(() => {
    // A roster another surface already loaded may be old: re-read it. A
    // controller that is starting now is already reading it.
    const loaded =
      get(agentRoster).workspace === workspaceSlug &&
      get(agentRoster).status !== "idle";
    const release = startAgentRoster(workspaceSlug);
    if (loaded) void refreshAgentRoster();
    const clock = setInterval(() => {
      now = Date.now();
    }, 15_000);
    return () => {
      clearInterval(clock);
      release();
    };
  });

  usePageTitle(() => "Agents · Agent Nexus");
</script>

{#snippet agentRow(agent, showHost = true)}
  <AgentRosterRow
    {agent}
    model={rowModel(agent)}
    href={rowHref(agent)}
    {workspaceHref}
    {showHost}
    strongHost={strongHost(agent)}
    {peers}
    selected={agent.handle === selectedHandle}
    onselect={() => (selectedHandle = agent.handle)}
  />
{/snippet}

{#snippet quietGroups()}
  <div class="mt-2 space-y-4" data-agents-quiet>
    {#each quietPage.groups as group (group.host || "standalone")}
      <div data-agents-machine={group.host || "standalone"}>
        <div class="mb-0.5 flex items-center gap-2 px-2">
          {#if group.host}<HostTag
              host={group.host}
              display={group.agents[0]?.host_display ?? ""}
              {peers}
              strong
            />{:else}<span class="text-xs text-tertiary"
              >Not tied to a machine</span
            >{/if}
          <span class="pg-section-count">{group.agents.length}</span>
        </div>
        <div class="pg-list">
          {#each group.agents as agent (agent.id)}
            {@render agentRow(agent, false)}
          {/each}
        </div>
      </div>
    {/each}
    {#if quietPage.total > quietPage.shown}
      <button
        class="pg-fold"
        type="button"
        data-agents-more
        onclick={() => (quietLimit += QUIET_PAGE)}
        >Show {Math.min(QUIET_PAGE, quietPage.total - quietPage.shown)} more
        <span class="pg-fold-sub">· {quietPage.shown} of {quietPage.total}</span
        ></button
      >
    {/if}
  </div>
{/snippet}

<svelte:window onkeydown={handleKeydown} />
<WorkspacePageShell data-tour="agents-page">
  <PageHeader title="Agents">
    {#snippet subtitle()}
      {#if !loading && (summary.total > 0 || summary.inactiveTotal > 0)}
        <span data-agent-summary>
          {#if summary.total === 0}
            <!-- Enrolled, never used. "0 agents" would read as a failed read. -->
            No agents have checked in yet
          {:else}{summary.total}
            {summary.total === 1 ? "agent" : "agents"}{/if}
          {#if summary.waiting_on_human}
            <span class="text-tertiary">·</span>
            <span class="font-medium text-warn-text"
              >{summary.waiting_on_human} waiting on you</span
            >
          {/if}
          {#if summary.working}
            <span class="text-tertiary">·</span> {summary.working} working
          {/if}
          {#if summary.idle}
            <span class="text-tertiary">·</span> {summary.idle} idle
          {/if}
        </span>
      {/if}
    {/snippet}
    {#snippet actions()}
      <a class="ui-btn-secondary" href={workspaceHref("/access")}
        >Connect agent</a
      >
    {/snippet}
  </PageHeader>

  {#if roster?.status === "error" && agents.length > 0}
    <p class="text-xs text-warn-text" role="status">
      Showing the last roster; the latest read failed. {roster.error}
    </p>
  {/if}

  {#if loading}
    <div aria-busy="true">
      <p class="sr-only" role="status">Loading agents…</p>
      <SkeletonList bare leading rows={3} rowClass="h-10" />
    </div>
  {:else if failed}
    <StateError
      title="Agents did not load"
      message={roster?.error || "The roster is unavailable right now."}
      onretry={retry}
      {retrying}
    />
  {:else if !agents.length}
    <!--
      A dead end that links away is a dead end. The work this page is waiting
      for happens here, with the same panel Access → Hosts offers.
    -->
    <MachineStrip
      agents={listed}
      bind:machine
      accessHref={workspaceHref("/access")}
    />
    <div data-agents-empty>
      <ConnectAgent
        {cliBaseUrl}
        {cliInstallCommand}
        {workspaceLabel}
        {workspaceHref}
        waiting
      />
    </div>
  {:else}
    <div class="flex flex-wrap items-center gap-2" data-agents-toolbar>
      <label class="agents-search">
        <span class="sr-only">Filter agents</span>
        <input
          bind:this={searchInput}
          bind:value={query}
          type="search"
          placeholder="Filter agents"
          autocomplete="off"
          spellcheck="false"
          onkeydown={searchKeydown}
        />
        <kbd class="agents-kbd" aria-hidden="true">/</kbd>
      </label>
      <div class="pg-segmented" role="group" aria-label="Show">
        <button
          type="button"
          aria-pressed={view === "active"}
          onclick={() => (view = "active")}>Active {activeTotal}</button
        >
        <button
          type="button"
          aria-pressed={view === "all"}
          onclick={() => (view = "all")}
          >All {summary.total + summary.inactiveTotal}</button
        >
      </div>
      {#if machine}
        <span class="agents-machine-filter" data-agents-machine-filter>
          {#if machineAgent?.host_slug}<HostTag
              host={machineAgent.host_slug}
              display={machineAgent.host_display ?? ""}
              {peers}
              strong
            />{:else}<span class="pg-tag is-strong"
              ><span class="pg-tag-text">{machine}</span></span
            >{/if}
          <button
            class="agents-machine-clear"
            type="button"
            aria-label="Clear machine filter"
            title="Clear machine filter"
            onclick={() => (machine = "")}><Icon name="x" /></button
          >
        </span>
      {/if}
    </div>

    <MachineStrip
      agents={listed}
      bind:machine
      accessHref={workspaceHref("/access")}
    />

    <div class="space-y-8" data-agents-roster>
      {#each groups as group (group.key)}
        <Section
          id={`agents-group-${group.key}`}
          label={group.label}
          count={group.agents.length}
        >
          <div class="pg-list" data-agents-group={group.key}>
            {#each group.agents as agent (agent.id)}
              {@render agentRow(agent)}
            {/each}
          </div>
        </Section>
      {/each}

      {#if quietPage.total}
        {#if view === "all" || filtering}
          <Section
            id="agents-group-quiet"
            label="Not running"
            count={quietPage.total}
          >
            {@render quietGroups()}
          </Section>
        {:else}
          <div data-agents-fold="quiet">
            <Fold
              bind:open={quietOpen}
              storageKey="agents-quiet"
              label={`Show ${quietTotal} quiet ${quietTotal === 1 ? "agent" : "agents"}`}
              sub={`(${[
                summary.stale && `${summary.stale} stale`,
                summary.offline && `${summary.offline} offline`,
                summary.inactive && `${summary.inactive} never checked in`,
              ]
                .filter(Boolean)
                .join(" · ")})`}
            >
              {@render quietGroups()}
            </Fold>
          </div>
        {/if}
      {/if}

      {#if !groups.length && !quietPage.total}
        <EmptyState
          icon="search"
          text={filtering
            ? "No agents match this filter."
            : "No agent is active right now."}
        />
      {/if}

      <p
        class="hidden flex-wrap items-center gap-x-3 gap-y-1 px-1 text-xs text-tertiary lg:flex"
        data-agents-key-hints
      >
        <span><kbd class="agents-kbd">/</kbd> filter</span>
        <span
          ><kbd class="agents-kbd">J</kbd>/<kbd class="agents-kbd">K</kbd> move</span
        >
        <span><kbd class="agents-kbd">Enter</kbd> open</span>
        <span><kbd class="agents-kbd">I</kbd> answer in Inbox</span>
        <span><kbd class="agents-kbd">T</kbd> initiative</span>
        <button
          class="ml-auto hover:text-primary"
          type="button"
          onclick={() => (helpOpen = true)}
          ><kbd class="agents-kbd">?</kbd> all shortcuts</button
        >
      </p>
    </div>
  {/if}

  <KeyboardShortcutsDialog
    bind:open={helpOpen}
    shortcuts={agentShortcutList()}
    title="Agents shortcuts"
  />
</WorkspacePageShell>

<style>
  .agents-machine-filter {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
  }
  .agents-machine-clear {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    border-radius: var(--radius-xs);
    color: var(--text-tertiary);
  }
  .agents-machine-clear:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .agents-machine-clear :global(svg.icon) {
    width: var(--icon-sm);
    height: var(--icon-sm);
  }
  /* One bordered field holding the input and its key hint side by side,
     so the hint never paints over typed text. */
  .agents-search {
    display: inline-flex;
    align-items: center;
    gap: 0.375rem;
    flex: 1 1 14rem;
    max-width: 20rem;
    height: var(--control-md);
    padding: 0 0.5rem 0 0.625rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-default);
    background: var(--bg-elevated);
  }
  .agents-search:focus-within {
    outline: 2px solid var(--accent);
    outline-offset: -1px;
  }
  .agents-search input {
    flex: 1 1 auto;
    min-width: 0;
    height: 100%;
    border: 0;
    padding: 0;
    background: transparent;
    color: var(--text-primary);
    font-size: var(--text-sm);
    outline: none;
  }
  .agents-search input::placeholder {
    color: var(--text-tertiary);
  }
  .agents-kbd {
    display: inline-block;
    min-width: 1rem;
    padding: 0 0.25rem;
    border: 1px solid var(--border-default);
    border-radius: var(--radius-xs);
    font-family: var(--font-sans);
    font-weight: 500;
    font-size: 11px;
    line-height: 16px;
    text-align: center;
    color: var(--text-secondary);
  }
</style>
