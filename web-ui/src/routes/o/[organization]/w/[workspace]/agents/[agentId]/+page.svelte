<script>
  import { onMount, tick } from "svelte";
  import { page } from "$app/stores";

  import {
    agentActivity,
    agentKindLabel,
    agentPresentationState,
    agentRuntimeLabel,
    agentStateLabel,
    formatDurationSeconds,
    inboxAskPath,
    taskPath,
    titleFromCardRef,
  } from "$lib/agentPresence.js";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import { agentRoster, startAgentRoster } from "$lib/agentRoster.js";
  import { authenticatedAgent } from "$lib/authSession";
  import { coreClient } from "$lib/coreClient";
  import { formatTime } from "$lib/time/format.js";
  import Time from "$lib/time/Time.svelte";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import TaskParticipation from "$lib/components/participation/TaskParticipation.svelte";
  import AgentActivitySection from "$lib/components/agents/AgentActivitySection.svelte";
  import AgentIdentityAside from "$lib/components/agents/AgentIdentityAside.svelte";
  import AgentOpenAsks from "$lib/components/agents/AgentOpenAsks.svelte";
  import AgentRecentInitiatives from "$lib/components/agents/AgentRecentInitiatives.svelte";
  import AgentRunsSection from "$lib/components/agents/AgentRunsSection.svelte";
  import AgentStateDot from "$lib/components/agents/AgentStateDot.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Tag from "$lib/components/page/Tag.svelte";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  let agentKey = $derived(decodeURIComponent($page.params.agentId ?? ""));
  let workspaceSlug = $derived($page.params.workspace);
  let workspaceHref = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  let highlightedRun = $derived($page.url.searchParams.get("run") ?? "");

  let detail = $state(null);
  let messages = $state([]);
  let principal = $state(null);
  let host = $state(null);
  let loading = $state(true);
  let error = $state("");
  let notFound = $state(false);
  let now = $state(Date.now());

  // The roster is the live source of state; the detail read adds history.
  let rosterAgent = $derived(
    $agentRoster.workspace === workspaceSlug
      ? ($agentRoster.agents.find(
          (candidate) =>
            candidate.handle === agentKey ||
            candidate.id === agentKey ||
            candidate.actor_id === agentKey,
        ) ?? null)
      : null,
  );
  let agent = $derived(rosterAgent ?? detail?.agent ?? null);
  let identity = $derived(
    agent
      ? parseAgentIdentity({
          ...agent,
          display: agent.display_name,
          host: agent.host_slug,
          host_display: host?.display_name,
        })
      : null,
  );
  /*
   * Core reports no state for an agent silent beyond 24h. Reading that as
   * "stale" put a warning on every agent that was merely not running; the
   * split lives in `agentPresence.js` so this page and the roster agree.
   */
  let presentationState = $derived(agentPresentationState(agent));
  let stateTone = $derived(
    presentationState === "waiting_on_human" || presentationState === "stale"
      ? "warn"
      : presentationState === "working"
        ? "ok"
        : "",
  );
  let canManage = $derived(Boolean($authenticatedAgent));
  let titles = $derived(
    new Map(
      (detail?.recent_cards ?? []).map((card) => [
        card.ref || `card:${card.handle}`,
        card.title,
      ]),
    ),
  );
  let activity = $derived(
    agentActivity({ notes: detail?.recent_notes ?? [], messages, limit: 20 }),
  );
  let openAsks = $derived(
    (detail?.open_asks ?? []).map((ask) => ({
      ask,
      href: inboxAskPath(ask),
      wait: formatTime(ask.created_at, { now, style: "relative" }),
    })),
  );
  let runs = $derived(detail?.recent_runs ?? []);
  let activeRun = $derived(agent?.active_run ?? null);
  let currentTaskRef = $derived(agent?.current_card_ref ?? "");
  let currentTaskTitle = $derived(
    agent?.current_card_title || titleFromCardRef(currentTaskRef, titles),
  );
  let participationTasks = $derived([
    ...(currentTaskRef
      ? [{ ref: currentTaskRef, title: currentTaskTitle }]
      : []),
    ...(detail?.recent_cards ?? []).map((card) => ({
      ref: card.ref || (card.handle ? `card:${card.handle}` : ""),
      title: card.title,
    })),
  ]);
  let runtime = $derived(agent ? agentRuntimeLabel(agent) : "");

  async function load(key = agentKey, { quiet = false } = {}) {
    if (!quiet) {
      loading = true;
      error = "";
      notFound = false;
    }
    try {
      // `summary=1`: the computed summary on every recent card, from a
      // candidate window core bounds, instead of a scan over everything the
      // agent has ever been assigned.
      const response = await coreClient.getAgent(key, { summary: 1 });
      if (key !== agentKey) return;
      detail = response ?? null;
      const actorId = response?.agent?.actor_id;
      const hostId = response?.agent?.host_id;
      const [events, principals, hostResponse] = await Promise.allSettled([
        actorId
          ? coreClient.listEvents({
              actor_id: actorId,
              type: "message_posted",
              limit: 20,
            })
          : Promise.resolve({ events: [] }),
        canManage && !principal
          ? coreClient.listPrincipals({ limit: 200 })
          : Promise.resolve(null),
        hostId ? coreClient.getHost(hostId) : Promise.resolve(null),
      ]);
      if (key !== agentKey) return;
      if (events.status === "fulfilled") {
        messages = Array.isArray(events.value?.events)
          ? events.value.events
          : [];
      }
      if (principals.status === "fulfilled" && principals.value) {
        principal =
          (principals.value.principals ?? []).find(
            (entry) => entry.agent_id === response?.agent?.id,
          ) ?? null;
      }
      if (hostResponse.status === "fulfilled") {
        host = hostResponse.value?.host ?? null;
      }
    } catch (loadError) {
      if (key !== agentKey) return;
      if (loadError?.status === 404) {
        notFound = true;
      } else if (!quiet) {
        error =
          loadError instanceof Error
            ? loadError.message
            : "This agent did not load.";
      }
    } finally {
      if (key === agentKey) loading = false;
    }
  }

  $effect(() => {
    const key = agentKey;
    detail = null;
    messages = [];
    principal = null;
    host = null;
    void load(key);
  });

  // Follow the roster: when it re-reads (events, timer), refresh history.
  let lastRosterLoad = 0;
  $effect(() => {
    const loadedAt = $agentRoster.loadedAt;
    if (!loadedAt || loading || !detail) return;
    // The roster stream can fire in bursts; one history re-read per 3 s.
    if (lastRosterLoad && loadedAt - lastRosterLoad < 3_000) return;
    const first = !lastRosterLoad;
    lastRosterLoad = loadedAt;
    if (!first) void load(agentKey, { quiet: true });
  });

  // A run linked from "via run …" scrolls into view once runs are loaded.
  $effect(() => {
    if (!highlightedRun || !runs.length) return;
    void tick().then(() => {
      document
        .querySelector(`[data-run-id="${CSS.escape(highlightedRun)}"]`)
        ?.scrollIntoView({ block: "center" });
    });
  });

  onMount(() => {
    const release = startAgentRoster(workspaceSlug);
    const clock = setInterval(() => {
      now = Date.now();
    }, 15_000);
    return () => {
      clearInterval(clock);
      release();
    };
  });

  usePageTitle(() => `${identity?.name || agentKey} · Agents · Agent Nexus`);
</script>

<WorkspacePageShell>
  {#if loading && !agent}
    <p class="text-sm text-secondary">Loading agent…</p>
  {:else if notFound}
    <PageHeader title={`No agent named ${agentKey}`}>
      {#snippet eyebrow()}<a
          class="hover:text-primary"
          href={workspaceHref("/agents")}>Agents</a
        >{/snippet}
      {#snippet subtitle()}
        It may have been revoked with its host, or the link is out of date.
        <a
          class="font-medium text-accent-text hover:underline"
          href={workspaceHref("/agents")}>Back to Agents</a
        >
      {/snippet}
    </PageHeader>
  {:else if error && !agent}
    <StateError
      title="This agent did not load"
      message={error}
      onretry={() => load()}
    />
  {:else if agent && identity}
    <div data-agent-header>
      <PageHeader title={identity.name}>
        {#snippet eyebrow()}
          <nav aria-label="Breadcrumb">
            <a class="hover:text-primary" href={workspaceHref("/agents")}
              >Agents</a
            >
            <span aria-hidden="true">/</span>
            <span class="text-secondary">{agent.handle || agentKey}</span>
          </nav>
        {/snippet}
        {#snippet meta()}
          <span class="inline-flex items-center gap-2">
            {#if identity.host}<HostTag
                host={identity.host}
                display={host?.display_name}
                strong
              />{/if}
            <span class="inline-flex items-center gap-1.5 text-sm">
              <AgentStateDot state={presentationState} />
              <span
                class={stateTone === "warn"
                  ? "text-warn-text"
                  : stateTone === "ok"
                    ? "text-accent-text"
                    : "text-secondary"}
                data-agent-state-label
                >{agentStateLabel(presentationState)}</span
              >
            </span>
            {#if agent.revoked_at}<Tag text="Revoked" tone="danger" />{/if}
          </span>
        {/snippet}
        {#snippet subtitle()}
          {agentKindLabel(agent)}{runtime ? ` · ${runtime}` : ""}
        {/snippet}
        {#snippet actions()}
          {#if openAsks.length}
            <a class="ui-btn-primary" href={workspaceHref(openAsks[0].href)}
              >Answer in Inbox</a
            >
          {/if}
        {/snippet}
      </PageHeader>
    </div>

    {#if error && !detail}
      <!-- The roster still knows this agent, so the page renders; without
           this line its empty asks, runs and notes would read as "none". -->
      <p
        class="flex flex-wrap items-center gap-x-2 text-xs text-warn-text"
        role="status"
        data-agent-detail-error
      >
        <span>Recent work, runs and notes did not load. {error}</span>
        <button
          class="font-medium text-accent-text hover:underline"
          type="button"
          onclick={() => load()}>Retry</button
        >
      </p>
    {/if}

    <div class="grid gap-10 lg:grid-cols-[minmax(0,1fr)_280px]">
      <div class="min-w-0 space-y-8">
        <AgentOpenAsks asks={openAsks} {workspaceHref} />

        <Section id="agent-now" label="Now">
          <div class="space-y-1.5 px-2 text-sm">
            {#if currentTaskRef}
              <p class="text-primary">
                <span class="text-secondary">On</span>
                <a
                  class="font-medium hover:underline"
                  href={workspaceHref(taskPath(currentTaskRef))}
                  >{currentTaskTitle || currentTaskRef}</a
                >
              </p>
            {:else}
              <p class="text-secondary">No current initiative.</p>
            {/if}
            {#if agent.last_progress_note}
              <p
                class="text-secondary [overflow-wrap:anywhere]"
                data-agent-note
              >
                “{agent.last_progress_note}”
                {#if agent.last_progress_at}
                  <span class="text-tertiary"
                    >· <Time value={agent.last_progress_at} {now} /></span
                  >
                {/if}
              </p>
            {/if}
            {#if activeRun}
              <p class="text-secondary">
                <span class="text-accent-text">Running</span>
                {activeRun.adapter}{activeRun.model
                  ? ` ${activeRun.model}`
                  : ""} for {formatDurationSeconds(
                  Number(activeRun.duration_seconds) +
                    Math.max(
                      0,
                      Math.floor((now - ($agentRoster.loadedAt || now)) / 1000),
                    ),
                )}
                <a
                  class="text-tertiary hover:text-primary hover:underline"
                  href="#runs">see run</a
                >
              </p>
            {/if}
            {#if !agent.last_signal_at}
              <EmptyState
                text="No signal yet: no run, note, write, or bridge check-in."
              />
            {/if}
          </div>
        </Section>

        <TaskParticipation
          tasks={participationTasks}
          agentId={agent.id}
          {workspaceHref}
          quietWhenEmpty
        />

        <AgentRunsSection
          {runs}
          highlighted={highlightedRun}
          {titles}
          {now}
          {workspaceHref}
        />

        <AgentActivitySection {activity} {titles} {now} {workspaceHref} />

        <AgentRecentInitiatives
          cards={detail?.recent_cards ?? []}
          truncated={detail?.cards_truncated === true}
          {now}
          {workspaceHref}
        />
      </div>

      <AgentIdentityAside
        {agent}
        bind:host
        {principal}
        {canManage}
        {now}
        {workspaceHref}
        onRevoked={() => load(agentKey, { quiet: true })}
      />
    </div>
  {/if}
</WorkspacePageShell>
