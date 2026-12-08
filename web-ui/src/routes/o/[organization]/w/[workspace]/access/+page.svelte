<script>
  import { onMount, tick } from "svelte";
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";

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
  import {
    accessTabForHash,
    defaultAccessTab,
    normalizeAccessTab,
  } from "$lib/components/access/accessTabs.js";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Tabs from "$lib/components/page/Tabs.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  /**
   * Access: who may do what in this workspace, in five tabs: People,
   * Agents (the directory: the agents that matter first, the long tail
   * behind a search and counted views), Machines (the one home of host
   * cards and bridge setup), Pending (agents asking for permissions,
   * machines asking to join; opens first when anything waits) and Audit.
   * Changing one agent's permissions happens in a panel that names that
   * agent.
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
  /** The tab the reader chose (or the URL named); "" until decided. */
  let chosenTab = $state("");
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
  let activeTab = $derived(chosenTab || "people");
  let tabList = $derived([
    { id: "people", label: "People" },
    { id: "agents", label: "Agents" },
    { id: "machines", label: "Machines" },
    {
      id: "pending",
      label: "Pending",
      count: pendingDecisionCount || null,
      warn: true,
    },
    { id: "audit", label: "Audit" },
  ]);
  let tabLabel = $derived(
    tabList.find((tab) => tab.id === activeTab)?.label ?? "",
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

  /** Switch tabs and keep the choice in `?tab=` (replace, no scroll). */
  function selectTab(id) {
    chosenTab = id;
    const url = new URL($page.url);
    if (url.searchParams.get("tab") === id) return;
    url.searchParams.set("tab", id);
    url.hash = "";
    void goto(`${url.pathname}${url.search}`, {
      replaceState: true,
      noScroll: true,
      keepFocus: true,
    });
  }

  async function showHostAgents(host) {
    directoryFilters = {
      tab: "overview",
      query: "",
      permission: "",
      hostId: host.id,
    };
    selectTab("agents");
    await tick();
    document.getElementById("agents")?.scrollIntoView({ block: "start" });
  }

  // `?tab=` wins; otherwise a `#fragment` picks its tab; otherwise the
  // first visit opens where the reader is needed, decided once when the
  // reads land so a pending poll never yanks the reader off a tab.
  $effect(() => {
    const named = normalizeAccessTab($page.url.searchParams.get("tab"));
    if (named) {
      chosenTab = named;
      return;
    }
    const fromHash = accessTabForHash($page.url.hash);
    if (fromHash) {
      chosenTab = fromHash;
      return;
    }
    if (chosenTab || !access.loaded) return;
    chosenTab = defaultAccessTab({
      pending: visibleAccessRequests.length + visiblePending.length,
      hosts: activeHosts.length,
      hostsReady:
        sections.hosts.status === "ready" && !sections.hosts.forbidden,
    });
  });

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
  <PageHeader title="Access" />
  <EmptyState
    icon="key"
    centered
    text="Sign in with a passkey to manage workspace access."
  >
    {#snippet action()}
      <a
        class="text-meta text-accent-text hover:underline"
        href={workspaceHref("/login")}>Go to sign in</a
      >
    {/snippet}
  </EmptyState>
{:else}
  <PageHeader title="Access">
    {#snippet subtitle()}
      <!-- Computed counts only; the tabs name themselves. -->
      {#if access.loaded && summaryLine && !accessRefused}
        <span class="tabular-nums" data-access-summary>{summaryLine}</span>
      {/if}
    {/snippet}
  </PageHeader>

  <!-- Tabs wait for every read, then appear together: rendering each as its
       read landed pushed everything below it around (CLS 0.2–0.8). -->
  {#if !access.loaded}<AccessPageSkeleton />{:else if accessRefused}
    <div class="pg-empty is-centered" data-access-refused>
      <Icon name="shield" />
      <p>Only workspace administrators can manage access.</p>
      <p class="text-micro">
        Ask a person who administers this workspace to make the change, or to
        grant you administration.
      </p>
    </div>
  {:else}
    <div class="space-y-3 empty:hidden">
      {#if showTourBanner}
        <Callout icon="spark" role="status">
          <p class="font-medium">
            Last step: connect the machine your agents run on
          </p>
          <p class="mt-0.5 text-secondary">
            Copy the setup prompt below into the agent you already use on that
            machine. Every agent on it can use the workspace from then on, with
            no per-agent setup.
          </p>
        </Callout>
      {/if}
      {#if access.notice}
        <div data-enrollment-notice>
          <Callout tone="neutral" onDismiss={() => (access.notice = "")}>
            {access.notice}
          </Callout>
        </div>
      {/if}
    </div>

    <Tabs
      ariaLabel="Access"
      tabs={tabList}
      active={activeTab}
      onChange={selectTab}
    />

    <div role="tabpanel" aria-label={tabLabel} data-access-tab={activeTab}>
      {#if activeTab === "pending"}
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
      {:else if activeTab === "agents"}
        {#if sections.hosts.status === "error"}
          <Callout tone="danger">{sections.hosts.error}</Callout>
        {:else if activeHosts.length}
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
        {:else if !standaloneAgents.length}
          <EmptyState
            icon="agents"
            text="No agents yet. They appear here once a machine is enrolled and an agent on it uses anx."
          >
            {#snippet action()}
              <button
                class="text-meta font-medium text-accent-text hover:underline"
                type="button"
                onclick={() => selectTab("machines")}>Set up a machine</button
              >
            {/snippet}
          </EmptyState>
        {/if}
        {@render principals("standalone")}
      {:else if activeTab === "machines"}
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
          onrename={access.renameHost}
          onrevoke={access.revokeHostAccess}
          onshowagents={showHostAgents}
        />
      {:else if activeTab === "audit"}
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
      {:else}
        {@render principals("people")}
      {/if}
    </div>
  {/if}
{/if}

{#snippet principals(view)}
  <AccessPrincipals
    {view}
    {humans}
    standalone={standaloneAgents}
    invites={pendingInvites}
    activeHumanCount={access.activeHumanPrincipalCount}
    selfId={$authenticatedAgent?.agent_id ?? ""}
    {hostedMode}
    peoplePath={$page.data?.shellCapabilities?.peoplePath || "/"}
    peopleLabel={$page.data?.shellCapabilities?.peopleLabel || "your account"}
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
{/snippet}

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
