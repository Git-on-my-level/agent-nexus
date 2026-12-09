<script>
  import { onMount } from "svelte";
  import { page } from "$app/stores";
  import { coreClient } from "$lib/coreClient";
  import { initializeAuthSession } from "$lib/authSession";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import {
    connectionName,
    errorMessage,
    humanizeInstants,
    readErrorExplanation,
    sourceLabel,
    workFreshness,
    workKey,
  } from "$lib/work/presentation.js";
  import { integrationGroups } from "$lib/work/health.js";
  import { formatTimestamp } from "$lib/time/format.js";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import SettingsLayout from "$lib/components/page/SettingsLayout.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import SignalBadge from "$lib/components/work/SignalBadge.svelte";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  let work = $state([]),
    capabilities = $state(null),
    loading = $state(true),
    error = $state(""),
    capabilityError = $state(""),
    nextCursor = $state(""),
    now = $state(Date.now());
  let requestId = 0;
  let workspaceHref = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  let groups = $derived(integrationGroups(work, now));

  /**
   * A source error is a JSON payload as often as it is a sentence. Printing
   * `{"code":"permission_denied","detail":…}` at a reader tells them nothing
   * they can act on, so the row says which source we cannot reach and when we
   * will try again. The source's own words sit under a disclosure, and the
   * raw payload is copyable for a bug report, not printed.
   */
  function refreshErrorPayload(item) {
    const raw = item?.refresh?.last_error;
    if (!raw) return "";
    if (typeof raw === "string") return raw;
    try {
      return JSON.stringify(raw, null, 2);
    } catch {
      return String(raw);
    }
  }
  function sourceMessage(item) {
    const raw = item?.refresh?.last_error;
    if (!raw || typeof raw === "string") return "";
    return humanizeInstants(String(raw.message ?? raw.detail ?? "").trim());
  }
  // Two connections to one tool read "GitHub · main" and "GitHub · jit";
  // a single one just says "GitHub".
  let labelCounts = $derived(
    groups.reduce((counts, group) => {
      counts[group.label] = (counts[group.label] || 0) + 1;
      return counts;
    }, {}),
  );
  function retryLine(item) {
    const next = formatTimestamp(item?.refresh?.next_due_at);
    return next ? ` · retrying ${next}` : "";
  }
  async function load(append = false) {
    const id = ++requestId;
    loading = true;
    error = "";
    capabilityError = "";
    try {
      await initializeAuthSession({
        fetchFn: globalThis.fetch.bind(globalThis),
        workspaceSlug: $page.params.workspace,
        authDriver: "integration-health",
      });
      const results = await Promise.allSettled([
        coreClient.listWork({
          limit: 100,
          cursor: append ? nextCursor : undefined,
        }),
        coreClient.getWorkCapabilities(),
      ]);
      if (id !== requestId) return;
      if (results[0].status === "fulfilled") {
        const result = results[0].value;
        if (!Array.isArray(result.work))
          throw new Error("Invalid work coverage response.");
        const records = append ? [...work, ...result.work] : result.work;
        work = [
          ...new Map(
            records.map((record) => [workKey(record), record]),
          ).values(),
        ];
        nextCursor = result.next_cursor || "";
      } else error = errorMessage(results[0].reason);
      if (results[1].status === "fulfilled")
        capabilities = results[1].value.capabilities;
      else capabilityError = errorMessage(results[1].reason);
    } catch (err) {
      if (id === requestId) error = errorMessage(err);
    } finally {
      if (id === requestId) loading = false;
    }
  }
  onMount(() => {
    void load();
    const timer = setInterval(() => {
      now = Date.now();
    }, 30_000);
    return () => {
      requestId++;
      clearInterval(timer);
    };
  });

  usePageTitle(() => "Integrations · Agent Nexus");
</script>

<SettingsLayout>
  <!-- No subtitle. The rows already carry each tool's last read, and the
       empty state says what to do when a tool has nothing here yet. -->
  <PageHeader title="Integrations"
    >{#snippet actions()}<button
        class="ui-btn-secondary"
        onclick={() => load()}
        disabled={loading}
        >{loading ? "Loading health…" : "Reload health"}</button
      ><a class="ui-btn-secondary" href={workspaceHref("/initiatives")}
        >Initiatives</a
      >{/snippet}</PageHeader
  >
  <div class="space-y-6">
    {#if error}<StateError
        title="Coverage could not be refreshed"
        message={error}
        onretry={() => load()}
        retrying={loading}
      />{/if}
    {#if capabilities?.refresh_executor_configured === false}<Callout
        tone="warn"
      >
        No refresh reader is configured: refresh requests queue but nothing
        reads sources.
      </Callout>{/if}
    {#if loading && !work.length}<p
        class="py-8 text-center text-sm text-tertiary"
        role="status"
      >
        Loading source coverage…
      </p>{:else if !groups.length && !error}<EmptyState
        icon="plug"
        centered
        text="No external sources yet. Register source-owned work and an approved reader to start collecting observations."
      />{/if}
    {#each groups as group (group.key)}
      <Section
        label={labelCounts[group.label] > 1
          ? connectionName(group.source)
          : group.label}
      >
        {#snippet action()}
          <span class="flex flex-wrap items-center gap-1.5">
            {#each [["fresh", "fresh", "ok"], ["stale", "stale", "warn"], ["error", "failed", "warn"], ["unknown", "unknown", "neutral"]] as [key, title, tone]}{#if group.counts[key]}<SignalBadge
                  {tone}>{group.counts[key]} {title}</SignalBadge
                >{/if}{/each}
            {#if group.source.connection_id}
              <CopyButton
                value={group.source.connection_id}
                label="Copy connection id"
                title={`Copy connection id (${group.source.connection_id})`}
                iconOnly
              />
            {/if}
          </span>
        {/snippet}
        <ul class="pg-group">
          {#each group.items as item (workKey(item))}{@const signal =
              workFreshness(item, now)}
            <li class="pg-group-row items-start">
              <div class="pg-group-label">
                <a
                  class="integration-title"
                  href={workspaceHref(
                    `/initiatives/${encodeURIComponent(workKey(item))}`,
                  )}>{item.title || item.ref}</a
                >{#if item.refresh?.last_error}
                  <p class="integration-error">
                    {readErrorExplanation(item.refresh.last_error)}{retryLine(
                      item,
                    )}
                  </p>
                  {#if typeof item.refresh.last_error === "object"}
                    <details class="mt-0.5 text-xs text-tertiary">
                      <summary class="w-fit cursor-pointer">Details</summary>
                      <p class="mt-1 flex items-start gap-1 break-words">
                        <span class="min-w-0 flex-1 [overflow-wrap:anywhere]"
                          >{sourceMessage(item)
                            ? `${sourceLabel(item.source)} said: ${sourceMessage(item)}`
                            : `${sourceLabel(item.source)} sent no message.`}</span
                        >
                        <CopyButton
                          value={refreshErrorPayload(item)}
                          label="Copy error"
                          iconOnly
                        />
                      </p>
                    </details>
                  {/if}
                {/if}
                <small
                  >Observed {formatTimestamp(
                    item.freshness?.last_observed_at,
                  ) || "never"} · refresh {item.refresh?.state || "unknown"} · next
                  {formatTimestamp(item.refresh?.next_due_at) ||
                    "not scheduled"}</small
                >
              </div>
              <span class="pg-group-control">
                <SignalBadge tone={signal.tone}>{signal.label}</SignalBadge>
              </span>
            </li>{/each}
        </ul>
      </Section>
    {/each}
    {#if nextCursor}<button
        class="ui-btn-secondary mx-auto"
        disabled={loading}
        onclick={() => load(true)}>Load more</button
      >{/if}
    <details class="text-xs text-tertiary">
      <summary class="cursor-pointer">Reported capabilities</summary>
      {#if capabilityError}<StateError
          message={capabilityError}
          onretry={() => load()}
          class="mt-2"
        />{:else if capabilities}<pre class="capabilities">{JSON.stringify(
            capabilities,
            null,
            2,
          )}</pre>{:else}<p class="mt-2">
          Capabilities have not been reported.
        </p>{/if}
    </details>
  </div>
</SettingsLayout>

<style>
  ul.pg-group {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .integration-title {
    font-weight: var(--weight-medium);
    color: var(--text-primary);
    overflow-wrap: anywhere;
  }
  .integration-title:hover {
    color: var(--accent-text);
  }
  .integration-error {
    margin: 2px 0 0;
    font-size: var(--text-xs);
    color: var(--status-warn);
    overflow-wrap: anywhere;
  }
  .capabilities {
    margin-top: var(--space-8);
    max-height: 20rem;
    overflow: auto;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    padding: var(--space-12);
    border-radius: var(--radius-md);
    background: var(--bg-sunken);
    font-family: var(--font-mono);
  }
</style>
