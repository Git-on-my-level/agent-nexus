<script>
  import { page } from "$app/stores";
  import { authenticatedAgent } from "$lib/authSession";
  import { coreClient } from "$lib/coreClient";
  import { liveAgentChanges } from "$lib/liveWorkspaceEvents.js";
  import {
    BRIDGE_STATE_HELP,
    bridgeBadge,
    hostBridgeStatus,
    observeHostBridge,
    summarizeBridgeFleet,
  } from "$lib/hostBridgeStatus.js";
  import { compactHostLabels, shortHost } from "$lib/agentIdentity.js";
  import { agentCountsByHost } from "$lib/agentPresence.js";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import HostTag from "$lib/components/page/HostTag.svelte";

  /**
   * Every machine as one wrapping row of tags: bridge state as the dot,
   * agents on it as the count. A tag sets the page's Machine filter. The
   * bridge setup explanation and `anx bridge install` appear once, behind
   * "Set up N", rather than under every machine; per-machine detail lives on
   * Access.
   *
   * @type {{ agents?: any[], machine?: string, accessHref?: string }}
   */
  let { agents = [], machine = $bindable(""), accessHref = "" } = $props();

  let hosts = $state([]);
  let failed = $state(false);
  let setupOpen = $state(false);
  let now = $state(Date.now());
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 15_000);
    return () => clearInterval(timer);
  });

  let scope = $derived(
    `${$page.params.organization}/${$page.params.workspace}/${$authenticatedAgent?.agent_id ?? ""}`,
  );
  let status = $derived(
    $hostBridgeStatus.workspace === scope ? $hostBridgeStatus : null,
  );
  let fleet = $derived(
    status
      ? summarizeBridgeFleet(hosts, status.hosts, status.checked, now)
      : { total: 0, live: 0 },
  );
  let counts = $derived(agentCountsByHost(agents));
  let peers = $derived(compactHostLabels(hosts));
  const DOT = { live: "accent", stale: "warn", revoked: "danger" };
  let chips = $derived(
    hosts
      .map((host) => {
        const badge = bridgeBadge(
          host,
          status?.hosts?.[host.id],
          now,
          !status || !status.checked.includes(host.id),
        );
        return {
          host,
          badge,
          dot: DOT[badge.state] ?? "",
          count: counts.get(host.id) ?? 0,
        };
      })
      // Live machines before revoked ones, busiest first.
      .sort(
        (a, b) =>
          Number(Boolean(a.host.revoked_at)) -
            Number(Boolean(b.host.revoked_at)) || b.count - a.count,
      ),
  );
  let needsSetup = $derived(
    chips.filter((c) => c.badge.state === "none" || c.badge.state === "stale"),
  );

  /*
   * Read every machine's bridge through the shared batch. Observations are
   * kept across host re-reads (add the new, release the gone) so a refresh
   * never stops and restarts the shared poll.
   */
  const observed = new Map();
  function releaseAll() {
    for (const release of observed.values()) release();
    observed.clear();
  }
  $effect(() => {
    const key = scope;
    const ids = new Set(hosts.filter((h) => !h.revoked_at).map((h) => h.id));
    for (const [entry, release] of observed) {
      if (
        !ids.has(entry.split("\u0000")[1]) ||
        !entry.startsWith(`${key}\u0000`)
      ) {
        release();
        observed.delete(entry);
      }
    }
    for (const id of ids) {
      const entry = `${key}\u0000${id}`;
      if (!observed.has(entry)) observed.set(entry, observeHostBridge(key, id));
    }
  });
  $effect(() => releaseAll);

  $effect(() => {
    void scope;
    hosts = [];
    failed = false;
    let active = true,
      busy = false,
      again = false;
    async function load() {
      if (!active || document.hidden) return;
      if (busy) {
        again = true;
        return;
      }
      busy = true;
      try {
        const result = await coreClient.listHostSummaries();
        if (active) {
          hosts = result?.hosts ?? [];
          failed = false;
        }
      } catch {
        if (active) failed = true;
      } finally {
        busy = false;
        if (again && active) {
          again = false;
          void load();
        }
      }
    }
    void load();
    const release = liveAgentChanges({
      client: coreClient,
      onChange: () => void load(),
      skipInitial: true,
    });
    const visible = () => {
      if (!document.hidden) void load();
    };
    document.addEventListener("visibilitychange", visible);
    return () => {
      document.removeEventListener("visibilitychange", visible);
      active = false;
      release();
    };
  });

  function pick(id) {
    machine = machine === id ? "" : id;
  }
</script>

{#if hosts.length || failed}
  <section class="machine-strip" aria-labelledby="machine-strip-label">
    <div class="pg-section-head">
      <h2 class="pg-section-label" id="machine-strip-label">Machines</h2>
      {#if fleet.total}<span class="pg-section-count" data-bridge-fleet-summary
          >{fleet.live} of {fleet.total}
          {fleet.total === 1 ? "machine" : "machines"} live on the bridge</span
        >{/if}
      {#if needsSetup.length}
        <button
          class="pg-section-action"
          type="button"
          aria-expanded={setupOpen}
          data-bridge-setup-toggle
          onclick={() => (setupOpen = !setupOpen)}
          >{setupOpen ? "Hide setup" : `Set up ${needsSetup.length} ›`}</button
        >
      {/if}
    </div>
    {#if failed}<p class="pg-section-quiet">
        Machine status could not be refreshed.
      </p>{/if}
    <div class="flex flex-wrap gap-1.5">
      {#each chips as chip (chip.host.id)}
        <span
          class="inline-flex"
          data-host-bridge={chip.host.id}
          data-bridge-state={chip.badge.state}
        >
          <HostTag
            host={chip.host.slug}
            display={chip.host.display_name}
            {peers}
            dot={chip.dot}
            count={chip.count > 0 ? chip.count : null}
            strong
            title={`${chip.host.display_name || chip.host.slug} · ${chip.badge.label}. ${BRIDGE_STATE_HELP[chip.badge.state] ?? ""}`}
            pressed={machine === chip.host.id}
            onclick={() => pick(chip.host.id)}
          />
          <span class="sr-only">{chip.badge.label}</span>
        </span>
      {/each}
    </div>
    {#if setupOpen && needsSetup.length}
      <div class="mt-2" data-bridge-setup>
        <Callout tone="neutral" icon="spark">
          <p>
            Automatic answer delivery, Git retries and file sync need the
            bridge. Run this on
            {#each needsSetup as chip, i (chip.host.id)}{i
                ? i === needsSetup.length - 1
                  ? " and "
                  : ", "
                : ""}<b translate="no"
                >{shortHost(chip.host.slug, chip.host.display_name)}</b
              >{/each}:
          </p>
          <p class="mt-1.5 inline-flex items-center gap-1">
            <code class="rounded-xs bg-sunken px-1.5 py-0.5 text-primary"
              >anx bridge install</code
            >
            <CopyButton
              value="anx bridge install"
              iconOnly
              title="Copy command"
            />
          </p>
          {#snippet actions()}
            {#if accessHref}<a
                class="text-xs text-secondary hover:text-primary"
                href={accessHref}>Machine details</a
              >{/if}
          {/snippet}
        </Callout>
      </div>
    {/if}
    {#if hosts.length === 100}<p class="pg-section-quiet mt-1">
        Showing the 100 most recent visible machines.
      </p>{/if}
  </section>
{/if}
