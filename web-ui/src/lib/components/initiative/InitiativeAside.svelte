<script>
  import ActorLabel from "$lib/components/ActorLabel.svelte";
  import InfoTip from "$lib/components/InfoTip.svelte";
  import { untrack } from "svelte";
  import PanelToggle from "$lib/components/layout/PanelToggle.svelte";
  import { authenticatedAgent } from "$lib/authSession";
  import {
    adoptPanelPreference,
    panelAutoCollapsed,
    panelCollapsed,
    SHELL_PANELS,
    writePanelPreference,
  } from "$lib/shellPanels.js";
  import {
    actorDisplayLabel,
    actorRegistry,
    principalRegistry,
  } from "$lib/actorSession";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";
  import { safeSourceHref, sourceLabel } from "$lib/work/presentation.js";

  /**
   * The initiative's facts, as a key-value list with hairlines: where it
   * came from, who owns it, its project and dates. Collapsible, remembered
   * per viewer by the page.
   *
   * @type {{ work: any }}
   */
  let { work } = $props();
  /**
   * Is the Source block saying anything? A task created here with nobody on
   * it answers "Agent Nexus" and "Not assigned", which is two rows of nothing.
   */
  let sourceDetailsWorthShowing = $derived(
    Boolean(
      work?.owner ||
      (work?.source?.authority && work.source.authority !== "nexus") ||
      work?.source?.native_id ||
      work?.source?.url,
    ),
  );
  /**
   * Does the rail have anything in it?
   *
   * With no outside source and nothing waiting on the reader, the rail is a
   * heading, a tip about an absence and a link to an empty Inbox view — 18rem
   * of the window spent saying nothing. It starts collapsed there; the
   * viewer's own choice still wins, because `panelCollapsed` reads this only
   * as the default.
   */
  let railWorthShowing = $derived(
    Boolean(
      sourceDetailsWorthShowing ||
      work?.project_ref ||
      work?.start_at ||
      work?.due_at,
    ),
  );
  /**
   * The right rail collapses, remembered per viewer. It stacks below the
   * content under `xl` anyway, so the toggle only has work to do on a wide
   * window — `shellPanels` disables it rather than offering a no-op.
   */
  let railPreference = $state(null);
  let viewportWidth = $state(0);
  let railViewerId = $derived($authenticatedAgent?.agent_id || "");
  // Read once per viewer; see `adoptPanelPreference` for why re-reading on
  // every identity tick would undo a collapse the viewer just made.
  let railPreferenceViewerId = $state(/** @type {string | null} */ (null));
  $effect(() => {
    const viewerId = railViewerId;
    const previousViewerId = untrack(() => railPreferenceViewerId);
    if (previousViewerId === viewerId) return;
    railPreference = adoptPanelPreference(SHELL_PANELS.RAIL, {
      fromViewerId: previousViewerId,
      toViewerId: viewerId,
    });
    railPreferenceViewerId = viewerId;
  });
  let collapsed = $derived(
    panelCollapsed({
      panel: SHELL_PANELS.RAIL,
      preference: railPreference,
      viewportWidth,
      defaultCollapsed: !railWorthShowing,
    }),
  );
  let railAutoCollapsed = $derived(
    panelAutoCollapsed({ panel: SHELL_PANELS.RAIL, viewportWidth }),
  );
  function toggleRail(collapsed) {
    railPreference = collapsed;
    writePanelPreference(SHELL_PANELS.RAIL, collapsed, railViewerId);
  }
  const DATES = [
    ["start_at", "Start"],
    ["due_at", "Due"],
  ];
</script>

<svelte:window bind:innerWidth={viewportWidth} />
<!-- `min-w-0`: a long project ref or source id must not widen the grid. -->
<aside
  class="pg-reading-aside"
  data-task-rail={collapsed ? "collapsed" : "expanded"}
  aria-label="Source and follow-through"
  data-initiative-aside
>
  <div class="mb-1.5 flex items-center justify-between gap-2">
    <h2 class="pg-section-label flex items-center gap-1.5">
      Details{#if !sourceDetailsWorthShowing}<InfoTip
          label="Where this initiative came from"
          text="This initiative was created here and nobody is assigned, so there is no outside tracker or owner to name."
        />{/if}
    </h2>
    <PanelToggle
      label="details"
      side="right"
      {collapsed}
      auto={railAutoCollapsed}
      onToggle={toggleRail}
    />
  </div>
  {#if !collapsed}
    <dl class="pg-kv">
      {#if sourceDetailsWorthShowing}
        <div>
          <dt>Authority</dt>
          <dd>
            {sourceLabel(work.source)}{#if work.source?.native_id}
              <span class="text-tertiary"> · </span><span
                class="font-mono text-secondary">{work.source.native_id}</span
              >{/if}
            {#if safeSourceHref(work.source?.url)}<a
                class="mt-0.5 block text-accent-text hover:underline"
                href={safeSourceHref(work.source.url)}
                target="_blank"
                rel="noreferrer"
                data-task-source-link
                aria-keyshortcuts="O"
                title="Open source record (O)">Open source record ↗</a
              >{/if}
          </dd>
        </div>
      {/if}
      {#if work.owner}
        <div>
          <dt>Owner</dt>
          <dd>
            <ActorLabel
              label={actorDisplayLabel(
                work.owner,
                $actorRegistry,
                $principalRegistry,
              )}
              seed={work.owner}
              size="xs"
            />
          </dd>
        </div>
      {/if}
      {#if work.project_ref}
        <div>
          <dt>Project</dt>
          <dd>{work.project_ref}</dd>
        </div>
      {/if}
      {#each DATES as [field, title] (field)}
        {#if work[field]}
          <div>
            <dt>{title}</dt>
            <dd>{formatAbsoluteDateTime(work[field])}</dd>
          </div>
        {/if}
      {/each}
    </dl>
    {#if work.source?.authority !== "nexus"}
      <p class="mt-2 text-xs text-tertiary">
        Status and workflow are owned by the source. A change there has to be
        requested and approved here first.
      </p>
    {/if}
  {/if}
</aside>
