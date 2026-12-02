<script>
  import ConnectAgent from "$lib/components/access/ConnectAgent.svelte";
  import HostRoster from "$lib/components/access/HostRoster.svelte";
  import RevokedHosts from "$lib/components/access/RevokedHosts.svelte";

  /**
   * The machines agents run on, and how to add one. Each host is one line
   * until it is opened; its agents are in the Agents directory, so this
   * section stays short however many personas a machine has minted. With
   * no hosts, the setup panel is open by default.
   */
  let {
    hosts = [],
    revokedHosts = [],
    countsByHost = new Map(),
    status = "idle",
    error = "",
    forbidden = false,
    arrivedHost = $bindable(null),
    enrollOpen = $bindable(false),
    canManage = false,
    cliBaseUrl = "",
    cliInstallCommand = "",
    workspaceLabel = "",
    workspaceHref = (path) => path,
    tokens = [],
    tokenError = "",
    now = Date.now(),
    oncreatetoken = async () => {},
    onrevoketoken = async () => {},
    onexclusions = async () => {},
    onrevoke = async () => {},
    onshowagents = undefined,
  } = $props();

  let showSetup = $derived(
    enrollOpen ||
      (status === "ready" && !forbidden && !hosts.length && !arrivedHost),
  );
</script>

<section id="hosts" class="scroll-mt-20" aria-labelledby="hosts-title">
  <div class="mb-2 flex items-baseline justify-between gap-3">
    <h2 id="hosts-title" class="text-meta font-semibold text-fg">
      Hosts
      {#if hosts.length}
        <span class="ml-1 font-normal text-fg-muted">{hosts.length}</span>
      {/if}
    </h2>
    {#if hosts.length}
      <button
        class="text-micro font-medium text-accent-text hover:text-accent-hover max-sm:min-h-11"
        type="button"
        aria-expanded={enrollOpen}
        onclick={() => (enrollOpen = !enrollOpen)}
        >{enrollOpen ? "Close" : "Enroll a machine"}</button
      >
    {/if}
  </div>

  {#if arrivedHost}
    <!--
      The machine the reader just set up answered. Say which one, and
      hand over the single next step rather than leaving them on a page
      whose work is done.
    -->
    <div
      class="mb-3 space-y-2 rounded-md border border-ok bg-ok-soft px-4 py-3"
      role="status"
      aria-live="polite"
      data-host-enrolled
    >
      <p class="flex items-center gap-2 text-meta font-medium text-ok-text">
        <span class="h-1.5 w-1.5 rounded-full bg-ok" aria-hidden="true"></span>
        Enrolled — {arrivedHost.slug}
      </p>
      <p class="text-micro text-fg-muted">
        Every agent on {arrivedHost.slug} can work in this workspace now. They appear
        under Agents as soon as each one uses <code>anx</code>.
      </p>
      <div class="flex flex-wrap items-center gap-2 pt-1">
        <button
          class="text-micro text-fg-muted hover:text-fg"
          type="button"
          onclick={() => {
            arrivedHost = null;
            enrollOpen = true;
          }}>Connect another machine</button
        >
      </div>
    </div>
  {/if}

  {#if showSetup}
    <div class="mb-3">
      <ConnectAgent
        {cliBaseUrl}
        {cliInstallCommand}
        {workspaceLabel}
        {workspaceHref}
        waiting={!hosts.length}
        {tokens}
        {tokenError}
        {now}
        oncreate={oncreatetoken}
        onrevoke={onrevoketoken}
      />
    </div>
  {/if}

  {#if status === "error"}
    <p class="rounded-md bg-danger-soft px-3 py-2 text-meta text-danger-text">
      {error}
    </p>
  {:else}
    <HostRoster
      {hosts}
      {countsByHost}
      {canManage}
      {now}
      {onexclusions}
      {onrevoke}
      {onshowagents}
    />
  {/if}
  <RevokedHosts hosts={revokedHosts} {now} />
</section>
