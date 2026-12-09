<script>
  import Section from "$lib/components/page/Section.svelte";
  import Fold from "$lib/components/page/Fold.svelte";
  import AnxRefChip from "$lib/components/AnxRefChip.svelte";
  import SignalBadge from "$lib/components/work/SignalBadge.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import EvidenceHandoff from "$lib/components/participation/EvidenceHandoff.svelte";
  import { isChipRef } from "$lib/refResolve.js";
  import { formatAbsoluteDateTime, formatTimestamp } from "$lib/time/format.js";
  import {
    connectionName,
    humanizeInstants,
    isNexusOwned,
    readErrorExplanation,
    sourceLabel,
    workKey,
  } from "$lib/work/presentation.js";
  import {
    evidenceSources,
    observationErrorText,
    observationStatusLabel,
    observationStatusTone,
  } from "$lib/work/evidence.js";

  /**
   * Evidence for an initiative: one line per source (what was read, how
   * often, when, and whether the last read held), the way to ask for a
   * fresh read, and — behind one Fold — the links those reads found, the
   * other connections mirroring this item and the raw reader reports.
   *
   * The section stays in the markup and hides when it has nothing to say
   * or offer: a task created here with no reader attached.
   *
   * @type {{
   *   work: any,
   *   observations: any[],
   *   mirrors?: any[],
   *   evidenceError?: string,
   *   notice?: string,
   *   refreshing?: boolean,
   *   workspaceHref: (path: string) => string,
   *   onRefresh: () => void,
   *   onRetry: () => void,
   *   chips: Record<string, any>,
   * }}
   */
  let {
    work,
    observations,
    mirrors = [],
    evidenceError = "",
    notice = "",
    refreshing = false,
    workspaceHref,
    onRefresh,
    onRetry,
    chips,
  } = $props();

  const LINK_PREVIEW = 6;
  let sources = $derived(evidenceSources(observations, work));
  let nexusOwned = $derived(isNexusOwned(work));
  let sourceName = $derived(sourceLabel(work?.source));
  let lastCheckedAt = $derived(work?.freshness?.last_observed_at || "");
  let refreshPending = $derived(
    ["queued", "running"].includes(work?.refresh?.state),
  );
  let refreshError = $derived(readErrorExplanation(work?.refresh?.last_error));
  let lastAttemptAt = $derived(work?.refresh?.last_attempt_at || "");
  let failedAttempts = $derived(Number(work?.refresh?.failures) || 0);
  let createdHere = $derived(
    nexusOwned && !lastCheckedAt && !observations.length,
  );
  /*
   * Is the section saying anything, or offering anything to do? A task with
   * an outside source always offers something: it can be checked now.
   */
  let worthShowing = $derived(
    Boolean(
      !nexusOwned ||
      sources.length ||
      observations.length ||
      evidenceError ||
      refreshError ||
      notice,
    ),
  );
  // Remembered per card, so opening another card starts folded again.
  let allLinksFor = $state("");
  let showAllLinks = $derived(allLinksFor === (work?.ref ?? ""));
  let linkCount = $derived(
    sources.reduce((sum, source) => sum + source.links.length, 0),
  );
  let foldLabel = $derived(
    [
      linkCount ? `${linkCount} ${linkCount === 1 ? "link" : "links"}` : "",
      mirrors.length
        ? `${mirrors.length} other ${mirrors.length === 1 ? "connection" : "connections"}`
        : "",
      observations.length ? "reader reports" : "",
    ]
      .filter(Boolean)
      .join(", "),
  );
</script>

<Section
  label="Evidence"
  class={worthShowing ? "" : "hidden"}
  data-task-evidence
>
  <EvidenceHandoff
    {observations}
    unavailable={Boolean(evidenceError) && !observations.length}
    note={createdHere
      ? "This initiative was created here, so there is no outside tracker to read back from."
      : ""}
  />
  {#if !createdHere}
    <!-- One line per source, not one block per read. -->
    {#each sources as source (source.key)}
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1.5">
        <p class="text-sm text-primary" data-evidence-source>
          <span class="font-medium">{source.name}</span><span
            class="text-secondary"
            >{` · ${source.reads === 1 ? "1 observation" : `${source.reads} observations`}`}{#if source.lastAt}{" · last "}<time
                datetime={source.lastAt}
                title={formatAbsoluteDateTime(source.lastAt)}
                >{formatTimestamp(source.lastAt)}</time
              >{/if}</span
          >
        </p>
        {#if source.latestRead}
          <SignalBadge tone={observationStatusTone(source.latestRead)}
            >{observationStatusLabel(source.latestRead)}</SignalBadge
          >
        {/if}
      </div>
      {#if source.latest && observationErrorText(source.latest) && source.latest.status === "error"}
        <p class="mt-1 break-words text-xs text-warn-text">
          Last read failed <time
            datetime={source.latest.observed_at}
            title={formatAbsoluteDateTime(source.latest.observed_at)}
            >{formatTimestamp(source.latest.observed_at)}</time
          >: {humanizeInstants(observationErrorText(source.latest))}
        </p>
      {/if}
      {#if source.latestRead?.uncertainty?.length}
        <ul class="mt-1.5 list-disc break-words pl-5 text-sm text-warn-text">
          {#each source.latestRead.uncertainty as item}<li>{item}</li>{/each}
        </ul>
      {/if}
    {:else}
      <p class="text-sm text-secondary">
        {lastCheckedAt ? "No reads loaded" : `Never read ${sourceName}`}
      </p>
    {/each}
    <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-2">
      {#if !nexusOwned}
        <button
          class="ui-btn-secondary"
          onclick={onRefresh}
          disabled={refreshing || refreshPending}
          >{refreshing
            ? "Checking…"
            : refreshPending
              ? "Check pending"
              : `Check ${sourceName} now`}</button
        >
      {/if}
      {#if lastAttemptAt && failedAttempts && !(sources[0]?.latest?.status === "error")}
        <span class="text-xs text-secondary"
          >Last attempt <time
            datetime={lastAttemptAt}
            title={formatAbsoluteDateTime(lastAttemptAt)}
            >{formatTimestamp(lastAttemptAt)}</time
          >, {failedAttempts} failed</span
        >
      {/if}
    </div>
  {/if}
  {#if refreshError && sources[0]?.latest?.status !== "error"}
    <p class="mt-2 break-words text-xs text-warn-text">{refreshError}</p>
  {/if}
  {#if notice}<p class="mt-2 text-xs text-secondary" role="status">
      {notice}
    </p>{/if}
  {#if evidenceError}<div class="mt-3">
      <StateError
        title="Evidence history unavailable"
        message={evidenceError}
        onretry={onRetry}
      />
    </div>{/if}
  {#if foldLabel}
    <div class="mt-2">
      <Fold label={`Show ${foldLabel}`} hideLabel="Hide evidence detail">
        <div class="space-y-4 px-2 pb-2 pt-1 text-sm">
          {#each sources.filter((source) => source.links.length) as source (source.key)}
            {@const visibleLinks = showAllLinks
              ? source.links
              : source.links.slice(0, LINK_PREVIEW)}
            <ul
              class="flex flex-wrap gap-x-3 gap-y-1"
              aria-label="Evidence links"
            >
              {#each visibleLinks as link (link.key)}
                <li class="min-w-0 break-words">
                  {#if link.ref && isChipRef(link.ref)}<AnxRefChip
                      refValue={link.ref}
                      {...chips}
                    />{:else if link.href}<a
                      class="text-accent-text hover:underline"
                      href={link.href}
                      target="_blank"
                      rel="noreferrer"
                      title={link.href}>{link.label} ↗</a
                    >{:else}<span class="text-secondary">{link.label}</span
                    >{/if}
                </li>
              {/each}
              {#if source.links.length > LINK_PREVIEW}
                <li>
                  <button
                    class="ui-prose-link text-xs"
                    type="button"
                    aria-expanded={showAllLinks}
                    onclick={() =>
                      (allLinksFor = showAllLinks ? "" : (work?.ref ?? ""))}
                    >{showAllLinks
                      ? "Show fewer"
                      : `${source.links.length - LINK_PREVIEW} more`}</button
                  >
                </li>
              {/if}
            </ul>
          {/each}
          {#if mirrors.length}
            <div>
              <h3 class="pg-section-label">
                Also tracked through {mirrors.length === 1
                  ? "another connection"
                  : `${mirrors.length} other connections`}
              </h3>
              <ul class="mt-1 space-y-1">
                {#each mirrors as mirror (workKey(mirror))}
                  <li>
                    <a
                      class="text-accent-text hover:underline"
                      href={workspaceHref(
                        `/initiatives/${encodeURIComponent(workKey(mirror))}`,
                      )}
                      >{mirror.source?.connection_id
                        ? connectionName(mirror.source)
                        : "Other connection"}</a
                    >
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
          {#if observations.length}
            <div>
              <h3 class="pg-section-label">Reader reports</h3>
              <ul class="mt-1 space-y-3">
                {#each observations as observation, index (observation.id || index)}
                  <li>
                    <p class="break-words text-xs text-tertiary">
                      {observation.reader_id ||
                        "unknown reader"}{#if observation.reader_revision}
                        @{observation.reader_revision}{/if}{#if observation.source_revision}
                        · <span class="font-mono"
                          >{observation.source_revision}</span
                        >{/if}
                    </p>
                    <pre
                      class="mt-1 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md bg-sunken p-3 font-mono text-xs">{JSON.stringify(
                        {
                          facts: observation.facts,
                          coverage: observation.coverage,
                          actor_id: observation.actor_id,
                          received_at: observation.received_at,
                          status: observation.status,
                          verification: observation.verification,
                        },
                        null,
                        2,
                      )}</pre>
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
        </div>
      </Fold>
    </div>
  {/if}
</Section>
