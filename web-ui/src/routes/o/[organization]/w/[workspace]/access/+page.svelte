<script>
  import { onMount, tick } from "svelte";
  import { page } from "$app/stores";

  import {
    actorDisplayLabel,
    actorRegistry,
    principalRegistry,
  } from "$lib/actorSession";
  import { liveAgentChanges } from "$lib/liveWorkspaceEvents.js";
  import { describeAuthAuditEvent } from "$lib/authAuditModel.js";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
  } from "$lib/authSession";
  import { coreClient } from "$lib/coreClient";
  import {
    buildAccessDirectory,
    directorySummary,
    hostNeighbours,
  } from "$lib/accessDirectory.js";
  import { accessErrorMessage as message } from "$lib/accessErrors.js";
  import { AccessPageData } from "$lib/accessPageData.svelte.js";
  import {
    claimPendingAccessCount,
    countPendingAccessItems,
    clearPendingAccessCount,
    publishPendingAccessForbidden,
    publishPendingAccessSources,
  } from "$lib/pendingAccessCount.js";
  import {
    isWorkspaceTourArrived,
    markWorkspaceTourArrived,
  } from "$lib/tourState";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import AccessPageSkeleton from "$lib/components/access/AccessPageSkeleton.svelte";
  import AccessAuditLog from "$lib/components/access/AccessAuditLog.svelte";
  import AccessPrincipals from "$lib/components/access/AccessPrincipals.svelte";
  import AgentAccessPanel from "$lib/components/access/AgentAccessPanel.svelte";
  import AgentDirectory from "$lib/components/access/AgentDirectory.svelte";
  import HostsSection from "$lib/components/access/HostsSection.svelte";
  import PendingAccess from "$lib/components/access/PendingAccess.svelte";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  /**
   * Access: who may do what in this workspace.
   *
   * Top to bottom: what is waiting on the reader (agents asking for
   * permissions, machines asking to join), the agents that matter (holding
   * permissions, busy today, or waiting) with the long tail behind a search
   * and three counted tabs, then hosts, people and the access log. Changing
   * one agent's permissions happens in a panel that names that agent.
   */
  let { data } = $props();

  const PENDING_POLL_MS = 5_000;

  let organizationSlug = $derived($page.params.organization);
  let workspaceSlug = $derived($page.params.workspace);
  let workspaceHref = $derived(
    bindWorkspaceHref(organizationSlug, workspaceSlug),
  );
  let canManageAccess = $derived(Boolean($authenticatedAgent));
  let hostedMode = $derived(
    data?.outOfWorkspaceMode === "hosted" ||
      $page.data?.shellCapabilities?.mode === "hosted",
  );

  let now = $state(Date.now());
  let enrollOpen = $state(false);
  let tourArrived = $state(false);
  /** The agent directory's search, filters and tab. */
  let directoryFilters = $state({
    tab: "overview",
    query: "",
    hostId: "",
    permission: "",
  });
  /** The one agent the access panel is open for, by principal id. */
  let panelAgentId = $state("");
  let restoringId = $state("");
  let restoreError = $state("");

  const access = new AccessPageData({
    publish: publishPending,
    canDecide: () => isHumanPrincipal,
    requestName,
  });
  let sections = $derived(access.sections);

  let activeHosts = $derived(access.hosts.filter((host) => !host.revoked_at));
  let revokedHosts = $derived(access.hosts.filter((host) => host.revoked_at));
  let hostById = $derived(new Map(access.hosts.map((host) => [host.id, host])));
  let hostAgentIds = $derived(
    new Set(
      access.hosts.flatMap((host) => (host.agents ?? []).map((a) => a.id)),
    ),
  );
  // A host agent's own name and host, by principal and actor id: the
  // request rows and audit sentences say "grok-bot-pm on grok-bot-vm-…"
  // rather than the raw handle. It is also which host's shared key can
  // request a given agent: a grant confirmation may only name a host when
  // the roster actually says there is one.
  let rosterAgents = $derived(
    new Map(
      access.hosts.flatMap((host) =>
        (host.agents ?? []).flatMap((agent) => {
          const named = { name: agent.name, host: host.slug };
          return [
            [agent.id, named],
            [agent.actor_id, named],
          ].filter(([id]) => id);
        }),
      ),
    ),
  );
  let humans = $derived(
    access.principals.filter(
      (principal) => principal.principal_kind === "human",
    ),
  );
  // Agents enrolled before hosts that were not adopted keep working until
  // revoked; they are the only agents listed outside a host.
  let standaloneAgents = $derived(
    access.principals.filter(
      (principal) =>
        principal.principal_kind === "agent" &&
        !principal.revoked &&
        !hostAgentIds.has(principal.agent_id),
    ),
  );
  // Deciding a grant is human-only, so an agent principal never sees the
  // requests — including the ones a person was reading a moment ago in this
  // same mounted page.
  let isHumanPrincipal = $derived(
    isHumanWorkspacePrincipal($authenticatedAgent),
  );

  // Rows are shown only while a current, unrefused read vouches for them.
  // Without this gate a refusal leaves the previous reader's rows, and their
  // live controls, beside the line explaining that they cannot be shown.
  let visibleAccessRequests = $derived(
    isHumanPrincipal && !sections.requests.forbidden
      ? access.accessRequests
      : [],
  );
  let visiblePending = $derived(
    sections.pending.forbidden ? [] : access.pending,
  );

  // What the shell badge counts, by core's own rule (`AccessSummary`), over
  // what this reader may actually see.
  let pendingDecisionCount = $derived(
    countPendingAccessItems(
      { enrollments: visiblePending, accessRequests: visibleAccessRequests },
      now,
    ),
  );
  let pendingInvites = $derived(
    access.invites.filter(
      (invite) => !invite.revoked_at && !invite.consumed_at,
    ),
  );
  // Every read on this page needs administration authority, so they are
  // refused together. Saying that once beats seven sections each describing
  // an empty workspace the reader was not allowed to see.
  let accessRefused = $derived(
    Object.values(sections).every((section) => section.forbidden),
  );
  let showTourBanner = $derived(
    tourArrived &&
      canManageAccess &&
      sections.hosts.status === "ready" &&
      !sections.hosts.forbidden &&
      activeHosts.length === 0,
  );

  // One entry per agent on a live host. Grants come from the roster, and
  // from the complete principal list where the roster does not carry them.
  let directory = $derived(
    buildAccessDirectory({
      hosts: activeHosts,
      principals: access.principals,
      requests: visibleAccessRequests,
      now,
    }),
  );
  let countsByHost = $derived.by(() => {
    const counts = new Map();
    for (const entry of directory) {
      if (entry.status === "revoked") continue;
      const row = counts.get(entry.hostId) ?? {
        active: 0,
        idle: 0,
        archived: 0,
      };
      if (entry.status === "archived") row.archived += 1;
      else if (entry.active) row.active += 1;
      else row.idle += 1;
      counts.set(entry.hostId, row);
    }
    return counts;
  });
  let summaryLine = $derived(
    activeHosts.length ? directorySummary(directory, activeHosts.length) : "",
  );
  let panelEntry = $derived(
    panelAgentId
      ? (directory.find((entry) => entry.id === panelAgentId) ?? null)
      : null,
  );

  function nameFor(id) {
    const raw = String(id ?? "").trim();
    if (!raw) return "";
    const label = actorDisplayLabel(raw, $actorRegistry, $principalRegistry);
    return label && label !== raw ? label : "";
  }

  function principalName(principal) {
    return (
      nameFor(principal?.actor_id) ||
      nameFor(principal?.agent_id) ||
      principal?.username ||
      "Unnamed"
    );
  }

  function requestName(request) {
    return (
      rosterAgents.get(request?.principal_id)?.name ||
      nameFor(request?.actor_id) ||
      nameFor(request?.principal_id) ||
      request?.username ||
      "An agent"
    );
  }

  // The shell badge and this page show the same number, from the same read.
  function publishPending(forbidden = false) {
    if (!workspaceSlug) return;
    if (forbidden) publishPendingAccessForbidden(workspaceSlug);
    else
      publishPendingAccessSources(workspaceSlug, {
        enrollments: visiblePending,
        accessRequests: visibleAccessRequests,
      });
  }

  function auditSentence(event) {
    return describeAuthAuditEvent(event, {
      nameFor: (id) => {
        const agent = rosterAgents.get(String(id ?? "").trim());
        return agent ? `${agent.name} on ${agent.host}` : nameFor(id);
      },
      hostName: (hostId) => hostById.get(hostId)?.slug ?? "",
    });
  }

  async function archiveFromPanel(entry) {
    await access.archiveAgent(entry);
    panelAgentId = "";
  }

  async function restoreFromRow(entry) {
    restoringId = entry.id;
    restoreError = "";
    try {
      await access.restoreAgent(entry);
    } catch (cause) {
      restoreError = message(cause, `${entry.name} was not restored.`);
    } finally {
      restoringId = "";
    }
  }

  const rereadGrants = () =>
    Promise.all([access.loadHosts(), access.loadPeople()]);

  async function showHostAgents(host) {
    directoryFilters = {
      tab: "overview",
      query: "",
      permission: "",
      hostId: host.id,
    };
    await tick();
    document.getElementById("agents")?.scrollIntoView({ block: "start" });
  }

  // `#host-<slug>` and `#host-requests` links (agent pages, the CLI's
  // verification URL) land on the right card once hosts have loaded.
  $effect(() => {
    if (!access.loaded) return;
    const hash = $page.url.hash;
    if (!hash) return;
    void tick().then(() => {
      document
        .getElementById(decodeURIComponent(hash.slice(1)))
        ?.scrollIntoView({ block: "start" });
    });
  });

  // An agent that leaves the directory (its host revoked) takes its panel.
  $effect(() => {
    if (panelAgentId && access.loaded && !panelEntry) panelAgentId = "";
  });

  $effect(() => {
    if (!workspaceSlug) return;
    if ($page.url.searchParams.get("from") === "tour") {
      markWorkspaceTourArrived(workspaceSlug);
    }
    tourArrived = isWorkspaceTourArrived(workspaceSlug);
  });

  // Identity can change under a mounted page: sign out and in, or a dev
  // persona switch. Held in a plain object rather than `$state` because it
  // records what the effect has already handled; making it reactive would
  // re-run the effect that writes it.
  const reader = { identity: "" };
  $effect(() => {
    const identity = [
      $authenticatedAgent?.agent_id ?? "",
      $authenticatedAgent?.actor_id ?? "",
      $authenticatedAgent?.principal_kind ?? "",
    ].join("|");
    if (identity === reader.identity) return;
    const firstReader = reader.identity === "";
    reader.identity = identity;
    // The first pass is the mount, which loads on its own.
    if (firstReader) return;
    // Every list here is inventory one principal was allowed to see: the
    // rows, the open panel and the shell count all go with the old reader.
    access.forget();
    panelAgentId = "";
    clearPendingAccessCount();
    if (canManageAccess) void access.loadAll();
  });

  onMount(() => {
    if (!canManageAccess) return;
    // This page polls pending access every few seconds; while it is open the
    // shell badge reads that instead of polling a second time.
    const releaseCount = claimPendingAccessCount();
    void access.loadAll();
    /*
     * Host cards show agent states; core's roster stream says when they move.
     * It is also what says a machine arrived: core publishes on this hub when
     * a headless enrollment completes, so the first machine shows up here with
     * no poll of its own and no reload — which is why there is no watcher on
     * the setup panel's token.
     */
    const stopAgentChanges = liveAgentChanges({
      client: coreClient,
      debounceMs: 600,
      onChange: () => access.loadHosts(),
      skipInitial: true,
    });
    const poll = setInterval(() => {
      now = Date.now();
      if (document.hidden) return;
      void access.loadPending();
    }, PENDING_POLL_MS);
    return () => {
      // First: a throw in either teardown below must not strand the claim and
      // leave the shell badge frozen for the rest of the session.
      releaseCount();
      clearInterval(poll);
      stopAgentChanges();
    };
  });

  usePageTitle(() => "Access · Agent Nexus");
</script>

{#if !canManageAccess}
  <div class="space-y-4">
    <h1 class="text-title text-fg">Access</h1>
    <div
      class="rounded-md border border-line bg-bg-soft px-4 py-10 text-center text-meta text-fg-muted"
    >
      <p>Sign in with a passkey to manage workspace access.</p>
      <p class="mt-2">
        <a
          class="text-accent-text hover:text-accent-text"
          href={workspaceHref("/login")}
        >
          Go to sign in
        </a>
      </p>
    </div>
  </div>
{:else}
  <div class="space-y-6 sm:space-y-8">
    <div>
      <!-- The subtitle carries computed counts only; the sections below name
           themselves. -->
      <h1 class="text-title text-fg">Access</h1>
      {#if access.loaded && summaryLine && !accessRefused}
        <p
          class="mt-1 text-micro tabular-nums text-fg-muted"
          data-access-summary
        >
          {summaryLine}
        </p>
      {/if}
    </div>

    <!-- Sections wait for every read, then appear together: rendering each as
         its read landed pushed everything below it around (CLS 0.2–0.8). -->
    {#if !access.loaded}<AccessPageSkeleton />{:else if accessRefused}
      <div
        class="rounded-md border border-line bg-bg-soft px-4 py-10 text-center text-meta text-fg-muted"
        data-access-refused
      >
        <p>Only workspace administrators can manage access.</p>
        <p class="mt-2 text-micro">
          Ask a person who administers this workspace to make the change, or to
          grant you administration.
        </p>
      </div>
    {:else}
      {#if showTourBanner}
        <aside class="tour-arrival-banner" role="status" aria-live="polite">
          <p class="tour-arrival-banner__title">
            Last step: connect the machine your agents run on
          </p>
          <p class="tour-arrival-banner__text">
            Copy the setup prompt below into the agent you already use on that
            machine. Every agent on it can use the workspace from then on, with
            no per-agent setup.
          </p>
        </aside>
      {/if}

      {#if access.notice}
        <p
          class="flex items-center gap-3 rounded-md border border-line bg-bg-soft px-3 py-2 text-micro text-fg-muted"
          role="status"
          data-enrollment-notice
        >
          <span class="min-w-0 flex-1">{access.notice}</span>
          <button
            class="shrink-0 hover:text-fg max-sm:min-h-11"
            type="button"
            onclick={() => (access.notice = "")}>Dismiss</button
          >
        </p>
      {/if}

      <PendingAccess
        requests={visibleAccessRequests}
        enrollments={visiblePending}
        count={pendingDecisionCount}
        {now}
        {requestName}
        requestHost={(request) =>
          rosterAgents.get(request.principal_id)?.host ?? ""}
        requestBusy={access.requestBusy}
        requestErrors={access.requestErrors}
        enrollmentBusy={access.enrollmentBusy}
        enrollmentErrors={access.enrollmentErrors}
        enrollmentsForbidden={sections.pending.forbidden}
        requestsHidden={(sections.requests.forbidden || !isHumanPrincipal) &&
          !sections.pending.forbidden &&
          sections.requests.status !== "idle"}
        enrollmentsError={sections.pending.status === "error"
          ? sections.pending.error
          : ""}
        requestsError={sections.requests.status === "error"
          ? sections.requests.error
          : ""}
        ondecide={access.decideAccessRequest}
        onenrollment={access.decideEnrollment}
      />

      {#if activeHosts.length && sections.hosts.status !== "error"}
        <AgentDirectory
          entries={directory}
          hosts={activeHosts}
          {now}
          bind:filters={directoryFilters}
          canRestore={isHumanPrincipal}
          restoring={restoringId}
          {restoreError}
          selectedId={panelAgentId}
          grantsIncomplete={!access.principalsComplete}
          onopen={(entry) => (panelAgentId = entry.id)}
          onrestore={restoreFromRow}
          onretry={rereadGrants}
        />
      {/if}

      <HostsSection
        hosts={activeHosts}
        {revokedHosts}
        {countsByHost}
        status={sections.hosts.status}
        error={sections.hosts.error}
        forbidden={sections.hosts.forbidden}
        bind:arrivedHost={access.arrivedHost}
        bind:enrollOpen
        canManage={canManageAccess}
        cliBaseUrl={data?.cliBaseUrl ?? ""}
        cliInstallCommand={$page.data?.workspace?.cliInstallCommand ?? ""}
        workspaceLabel={$page.data?.workspace?.label ||
          $page.params.workspace ||
          ""}
        {workspaceHref}
        tokens={access.tokens}
        tokenError={sections.tokens.error}
        {now}
        oncreatetoken={access.createToken}
        onrevoketoken={access.revokeToken}
        onexclusions={access.saveExclusions}
        onrevoke={access.revokeHostAccess}
        onshowagents={showHostAgents}
      />

      <AccessPrincipals
        {humans}
        standalone={standaloneAgents}
        invites={pendingInvites}
        activeHumanCount={access.activeHumanPrincipalCount}
        selfId={$authenticatedAgent?.agent_id ?? ""}
        {hostedMode}
        peoplePath={$page.data?.shellCapabilities?.peoplePath || "/"}
        peopleLabel={$page.data?.shellCapabilities?.peopleLabel ||
          "your account"}
        status={sections.principals.status}
        error={sections.principals.error}
        forbidden={sections.principals.forbidden}
        incomplete={!access.principalsComplete}
        {now}
        {workspaceHref}
        nameOf={principalName}
        oninvite={access.createHumanInvite}
        onrevokeinvite={access.withdrawInvite}
        onrevokeprincipal={access.revokePrincipalAccess}
        onopen={(principal) => (panelAgentId = principal.agent_id)}
      />

      <AccessAuditLog
        events={access.auditEvents}
        cursor={access.auditCursor}
        status={sections.audit.status}
        error={sections.audit.error}
        forbidden={sections.audit.forbidden}
        {now}
        sentence={auditSentence}
        onloadmore={access.loadMoreAudit}
      />
    {/if}
  </div>
{/if}

{#if panelEntry}
  <AgentAccessPanel
    entry={panelEntry}
    neighbours={hostNeighbours(directory, panelEntry)}
    canEdit={isHumanPrincipal}
    canArchive={isHumanPrincipal && Boolean(panelEntry?.hostId)}
    {workspaceHref}
    {now}
    onclose={() => (panelAgentId = "")}
    onsaved={rereadGrants}
    onarchive={archiveFromPanel}
    onrestore={access.restoreAgent}
  />
{/if}

<style>
  .tour-arrival-banner {
    padding: 0.95rem 1rem;
    border-radius: 0.75rem;
    border: 1px solid color-mix(in srgb, var(--accent) 35%, var(--line));
    background: color-mix(in srgb, var(--accent) 8%, var(--bg-soft));
  }
  .tour-arrival-banner__title {
    margin: 0 0 0.2rem 0;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--fg);
  }
  .tour-arrival-banner__text {
    margin: 0;
    font-size: 0.85rem;
    line-height: 1.5;
    color: var(--fg-muted);
  }
</style>
