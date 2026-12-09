<script>
  import ConnectAgent from "$lib/components/access/ConnectAgent.svelte";
  import HostRoster from "$lib/components/access/HostRoster.svelte";
  import RevokedHosts from "$lib/components/access/RevokedHosts.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import Section from "$lib/components/page/Section.svelte";

  /**
   * The machines agents run on, and how to add one: the single home of host
   * cards and bridge setup (Access › Machines). Each host is one line until
   * it is opened; its agents are in the Agents directory, so this section
   * stays short however many personas a machine has minted. With no hosts,
   * the setup panel is open by default.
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
    onrename = async () => {},
    onrevoke = async () => {},
    onshowagents = undefined,
  } = $props();

  let showSetup = $derived(
    enrollOpen ||
      (status === "ready" && !forbidden && !hosts.length && !arrivedHost),
  );
</script>

<Section
  label="Machines"
  count={hosts.length || null}
  id="hosts"
  class="scroll-mt-20"
>
  {#snippet action()}
    {#if hosts.length}
      <button
        class="font-medium text-accent-text hover:underline max-sm:min-h-11"
        type="button"
        aria-expanded={enrollOpen}
        onclick={() => (enrollOpen = !enrollOpen)}
        >{enrollOpen ? "Close" : "Enroll a machine"}</button
      >
    {/if}
  {/snippet}

  {#if arrivedHost}
    <!--
      The machine the reader just set up answered. Say which one, and
      hand over the single next step rather than leaving them on a page
      whose work is done.
    -->
    <div class="mb-3" aria-live="polite" data-host-enrolled>
      <Callout icon="check" role="status">
        <p class="font-medium text-primary">Enrolled — {arrivedHost.slug}</p>
        <p class="mt-0.5 text-secondary">
          Every agent on {arrivedHost.slug} can work in this workspace now. They appear
          under Agents as soon as each one uses <code>anx</code>.
        </p>
        {#snippet actions()}
          <button
            class="text-micro font-medium text-secondary hover:text-primary"
            type="button"
            onclick={() => {
              arrivedHost = null;
              enrollOpen = true;
            }}>Connect another machine</button
          >
        {/snippet}
      </Callout>
    </div>
  {/if}

  {#if showSetup}
    <div class="mb-4">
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
    <Callout tone="danger">{error}</Callout>
  {:else}
    <HostRoster
      {hosts}
      {countsByHost}
      {canManage}
      {now}
      {onexclusions}
      {onrename}
      {onrevoke}
      {onshowagents}
    />
  {/if}
  <RevokedHosts hosts={revokedHosts} {now} />
</Section>
