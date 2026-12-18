<script>
  /**
   * One card's summary, everywhere a card appears.
   *
   * This is the only renderer for a card's status in the app. A table row, a
   * board card, an Overview card, a task header, an Inbox context line and a
   * ⌘K result all render this component, which is what makes them agree: the
   * Tasks table and the Overview used to read the same task's state from
   * different fields and say different things about it.
   *
   * It renders whichever parts core sent — status, the stored phase when it
   * disagrees, progress, the next step, the step digest, owner, due, age,
   * source and the viewer's open asks — and `density` decides how many fit:
   *
   * - `row` — one line: status, the stored phase when it disagrees, progress
   *   and the viewer's asks. For a table cell, a board card and a search
   *   result. No age: a row-density host is a list, and it either has a time
   *   column of its own or no room for one, so where the age goes is its
   *   call — and no source status word, for the same reason: a fourth badge
   *   here turned every Tasks row two lines tall.
   * - `card` — the Overview card: a status line with its age, any hints, a
   *   progress bar, the step lists or the next step, and a meta line.
   * - `phase` — the stored workflow phase alone ("In progress", "In
   *   review"), for a list column of its own beside the status.
   * - `header` — a page header, which has room for words: one status line
   *   carrying the status, progress with its unit, the age with the verb that
   *   says what it is about, and who the next step is with; then, under it,
   *   the computed reason — but only when core named a cause, because a
   *   reason that restates its badge is dropped from the model itself. Then
   *   any hints, due and asks.
   *
   * There is no branching on whether the card is an initiative, which board
   * it is on, or who is looking. A part is shown when core sent it and the
   * density has room; that is the whole rule.
   *
   * `summary` is a `workSummaryModel` result. `ownerLabel` is the owner's
   * display name, resolved by the caller — the model carries core's actor
   * ref, and the actor directory is the page's to read, not a badge's.
   */
  import { tooltip } from "$lib/actions/tooltip.js";
  import FreshnessBadge from "$lib/components/FreshnessBadge.svelte";
  import { ageTitle, formatAge } from "$lib/ageBadge.js";
  import { formatElapsed } from "$lib/time/format.js";
  import Time from "$lib/time/Time.svelte";
  import { statusChip } from "$lib/workSummary.js";

  let {
    summary = null,
    /**
     * `row` | `card` | `header` | `badge`. `badge` is the status line alone
     * (status and the moot flag) for a host that draws its own progress and
     * has no room for owner, due or asks — a dashboard panel's header.
     */
    density = "row",
    /** The card's title, for the accessible name of the progress bar only. */
    title = "",
    /** Owner display name; omitted where the surface has its own column. */
    ownerLabel = "",
    /**
     * Who the next step is with, as the caller resolved it: "waiting on
     * David". Header density only, and on the status line rather than under
     * it — the point of the line is that there is one of it.
     *
     * Like `ownerLabel`, this is a display string the page owns. The model
     * carries core's actor refs; which of them is the one acting next, and
     * what that person is called, is the page's question to answer.
     */
    waitingLabel = "",
    /** Where the card lives, when the surface tells several apart. */
    placeLabel = "",
    now = Date.now(),
    class: extraClass = "",
  } = $props();

  let status = $derived(summary?.status ?? null);
  let setStatus = $derived(summary?.setStatus ?? null);
  /*
   * The phase the card is filed under: the one core says disagrees with the
   * status when it sent one, else the phase itself (`phaseHint`).
   */
  let phase = $derived.by(() => {
    if (density !== "phase") return null;
    if (setStatus) return setStatus;
    const key = summary?.phaseHint ?? "";
    return key && key !== "unknown" ? statusChip(key) : null;
  });
  /*
   * Notes that are not the card's state: "No plan", and whatever core adds
   * next. They are deliberately absent from `row` density — a list of fifty
   * tasks, most of which have no plan, would say so fifty times, which is
   * what moving `no_plan` out of the status was for.
   */
  let hints = $derived(
    density === "row"
      ? []
      : (summary?.hints ?? []).filter(
          // A hint that names the status itself is the badge said twice.
          (hint) => hint.key !== summary?.status?.state,
        ),
  );
  let progress = $derived(summary?.progress ?? null);
  let attention = $derived(summary?.attention ?? null);
  // An incomplete ask sample says so only on a page header: on a board card
  // or a table row "Waiting status unknown" was noise beside every row.
  let attentionUnknown = $derived(
    density === "header" && !attention && summary?.attentionTruncated === true,
  );
  /*
   * The computed reason, as the badge's accessible name and tooltip. At header
   * density it is also on screen: a page has room for the sentence, and
   * "Blocked" without "waiting on review" sends the reader looking for it.
   *
   * No tooltip where there is no reason. `workSummary.js` drops a reason that
   * only restates the label, and a tip reading "Backlog" over a badge reading
   * `Backlog` is a hover that costs a reader a second to learn nothing.
   */
  let statusTitle = $derived(
    [status?.label, status?.reason].filter(Boolean).join(" — "),
  );
  /*
   * How old the card is — a different question from when it last moved.
   *
   * Core sends both a creation instant and the seconds it measured at read
   * time, and marks the seconds as excluded from change detection for this
   * reason: an age computed from them freezes on a page left open. The
   * instant wins; the seconds are the fallback for a core that sends only
   * those, anchored once so the age still counts up.
   */
  let openedAt = $derived.by(() => {
    if (summary?.createdAt) return summary.createdAt;
    if (summary?.age == null) return "";
    return new Date(now - summary.age * 1000).toISOString();
  });
  /** The sentence behind the count. */
  let progressLabel = $derived(
    progress ? `${title || "Checklist"}: ${progress.sentence}` : "",
  );
  // Core samples the viewer's open asks; a capped window is a lower bound and
  // has to read as one rather than as an exact count.
  let attentionWaitingLabel = $derived.by(() => {
    if (!attention) return "";
    const at =
      attention.oldestAt ||
      (attention.oldestAge == null
        ? ""
        : new Date(now - attention.oldestAge * 1000).toISOString());
    const elapsed = at ? now - Date.parse(at) : NaN;
    // Duration of the wait ("15m", "47d"), not a relative instant ("15 min ago").
    const age = formatElapsed(elapsed);
    return `waiting on you${age ? ` ${age}` : ""}`;
  });

  let attentionTitle = $derived.by(() => {
    if (!attention) return "";
    /*
     * The oldest ask's age in the same words every other age on the page
     * uses. Core sends it as seconds at read time, so it becomes an instant
     * to format: rounding straight to hours called an ask raised a minute
     * ago "1h" and one from a month ago "720h".
     */
    const firedAt =
      attention.oldestAt ||
      (attention.oldestAge == null
        ? ""
        : new Date(now - attention.oldestAge * 1000).toISOString());
    const oldest = firedAt ? attentionWaitingLabel : "";
    const bound = attention.truncated || summary?.attentionTruncated;
    return [
      `${attention.count}${bound ? " or more" : ""} open ${attention.count === 1 ? "ask" : "asks"} for you`,
      oldest,
    ]
      .filter(Boolean)
      .join(", ");
  });
</script>

{#if density === "phase"}
  <span
    class="summary__phase {extraClass}"
    data-work-summary="phase"
    data-summary-phase={phase?.state}>{phase?.label ?? "—"}</span
  >
{:else if status}
  <span
    class="summary summary--{density} {extraClass}"
    data-work-summary={density}
  >
    <span class="summary__status-line">
      <span
        class="ui-badge ui-badge--{status.tone} summary__badge"
        data-health={status.state}
        aria-label={statusTitle}
        use:tooltip={status.reason ? statusTitle : ""}
      >
        <span class="summary__glyph" aria-hidden="true">{status.glyph}</span>
        <span class="summary__label">{status.label}</span>
      </span>
      {#if summary?.moot?.flagged}
        <!-- Core's overtaken-by-events evidence: every known linked source is
             terminal while this card or ask still waits. It never closes
             anything on its own — the badge carries the evidence so a reader
             can. -->
        <span
          class="ui-badge ui-badge--neutral summary__badge"
          data-moot
          aria-label={summary.moot.reason || "Possibly moot"}
          use:tooltip={summary.moot.reason || "Possibly moot"}
        >
          <span class="summary__glyph" aria-hidden="true">∅</span>
          <span class="summary__label">Possibly moot</span>
        </span>
      {/if}
      {#if setStatus && density !== "badge"}
        <!-- Core sends the stored phase only when it disagrees with what it
             computed. Saying both is the point: "Blocked · marked in
             progress" tells the reader the board is wrong, not the card. -->
        <span class="summary__set" data-summary-set-status={setStatus.state}
          >· marked {setStatus.label.toLocaleLowerCase()}</span
        >
      {/if}
      {#if density !== "row" && density !== "badge" && summary.sourceStatusShown}
        <!--
          The source's own word for where this stands — "In UAT", "awaiting
          triage". It sits beside the computed status rather than replacing
          it: the two answer different questions, and a tracker's vocabulary
          is the one its users speak. Core sends it only for a non-Nexus
          authority, so a card created here never grows this badge.

          Not at row density: the badge cannot wrap by design, and a fourth
          one in a 12rem Status cell is what made every Tasks row two lines
          tall. A row still shows the word where it is the only readable
          answer — for a state Nexus has no name for the status label *is*
          the source's word, which is also why this badge is skipped when it
          would repeat it.
        -->
        <span
          class="ui-badge ui-badge--neutral summary__badge"
          data-summary-source-status>{summary.sourceStatus}</span
        >
      {/if}
      {#if density === "header" && progress}
        <!--
          Progress belongs with the badges, not under them: it states where the
          card is, which is what the badge beside it does, and the line below is
          for the one thing that explains it. `3/7` reads as a date to a screen
          reader, so the sentence is the accessible name.
        -->
        <span
          class="summary__count"
          data-summary-progress
          role="img"
          aria-label={progressLabel}
          use:tooltip={progressLabel}>{progress.label}</span
        >
      {/if}
      {#if density === "header" && waitingLabel}
        <span class="summary__waiting" data-summary-waiting
          >· {waitingLabel}</span
        >
      {/if}
      {#if density !== "row" && density !== "badge" && summary.freshness}
        <!-- On a page header the badge says what the date is about. A bare
             "yesterday" next to a status badge and a "Live · updated just
             now" chip is the one thing on the line a reader cannot place. -->
        <FreshnessBadge
          at={summary.lastMovementAt}
          kind={summary.freshnessKind}
          expectationHours={summary.expectationHours}
          verb="moved"
          verbose={density === "header"}
          {now}
        />
      {/if}
    </span>

    {#if density !== "badge"}
      {#if density === "header" && status.reason}
        <span class="summary__reason" data-summary-reason>{status.reason}</span>
      {/if}

      {#if hints.length}
        <!-- Quiet, and under the status rather than beside it: a note about
           the card, not a second opinion on what state it is in. -->
        <span class="summary__hints" data-summary-hints>
          {#each hints as hint (hint.key)}
            <span data-summary-hint={hint.key}>{hint.label}</span>
          {/each}
        </span>
      {/if}

      {#if progress && density !== "header"}
        {#if density === "card"}
          <span class="summary__viz" data-summary-shape={summary.shape || null}>
            {#if summary.segments.length}
              <!--
              One row of segments, in plan order. The plan's real shape lives
              on the task page; at card size it became a block of colour that
              said less than naming the shape does.
            -->
              <span
                class="summary__bar"
                style:--summary-segments={summary.segments.length}
                role="img"
                aria-label={progressLabel}
              >
                {#each summary.segments as segment (segment.key)}
                  <span
                    class="seg"
                    data-status={segment.status}
                    class:seg--critical={segment.onCriticalPath}
                  ></span>
                {/each}
              </span>
            {:else}
              <progress
                value={progress.done}
                max={progress.total}
                aria-label={progressLabel}
              ></progress>
            {/if}
            <span class="summary__meta">
              <span class="summary__count" data-summary-progress
                >{progress.count}</span
              >
              {#if progress.truncated}
                <span
                  class="summary__partial"
                  use:tooltip={"Some linked work could not be read, so this is a lower bound."}
                  >at least</span
                >
              {/if}
              {#if summary.shapeLabel}
                <span class="summary__shape">{summary.shapeLabel}</span>
              {/if}
              {#if summary.overflow}<span>+{summary.overflow} more</span>{/if}
            </span>
          </span>
        {:else}
          <!--
          `3/7` reads as a date to a screen reader, so the compact densities
          carry the sentence as the accessible name: this is the only progress
          element they render, where card density has the labelled bar.
        -->
          <span
            class="summary__count"
            data-summary-progress
            role="img"
            aria-label={progressLabel}
            use:tooltip={progressLabel}
            >{density === "header" ? progress.label : progress.count}</span
          >
        {/if}
      {/if}

      {#if density === "card"}
        <!--
        What landed, what is moving, what is next. Three short lists instead
        of one "Next" line, because the question a reader opens a dashboard
        with is "where is this" and a single next step answers a third of it.
        Core bounds each list to three rows and counts the rest; a core that
        computes no digest falls back to the one next step it does send.
      -->
        {#if summary.steps?.groups.length}
          <span class="summary__steps" data-tile-steps>
            {#each summary.steps.groups as list (list.key)}
              <span class="step-label" data-tile-step-group={list.key}
                >{list.label}</span
              >
              <span class="step-rows">
                {#each list.items as step (step.key)}
                  <span class="step-row" data-tile-step={step.id}>
                    <span
                      class="step-title"
                      use:tooltip={{ text: step.title, ifClipped: true }}
                      >{step.title}</span
                    >
                    {#if step.status === "blocked"}
                      <span class="step-flag" data-tile-step-blocked
                        >blocked</span
                      >
                    {/if}
                    {#if step.at}
                      <!--
                      The span, not the `class` prop: a class handed to a
                      child component never picks up this file's scope, so
                      `.step-age` matched nothing and the date wrapped onto
                      its own line inside a 17rem card.
                    -->
                      <span class="step-age">
                        <Time value={step.at} {now} verb="moved" />
                      </span>
                    {/if}
                  </span>
                {/each}
                {#if list.more}
                  <span
                    class="step-row step-more"
                    data-tile-step-more={list.key}>+{list.more} more</span
                  >
                {/if}
              </span>
            {/each}
          </span>
        {:else if summary.next}
          <span class="summary__foot">
            <span class="summary__next" data-tile-next
              >Next: {summary.next.title}{summary.next.more
                ? ` +${summary.next.more}`
                : ""}</span
            >
          </span>
        {/if}
      {/if}

      {#if summary?.metrics?.length}
        <span class="summary__foot" data-summary-metrics>
          {#each summary.metrics as metric (metric.ref)}
            <span
              data-summary-metric={metric.ref}
              title={metric.observed_at
                ? ageTitle(metric.observed_at, "observed", now)
                : ""}
            >
              {metric.name}: {metric.latest?.state ??
                metric.latest?.value ??
                metric.status}{metric.unit ? ` ${metric.unit}` : ""}
              {#if metric.baseline}
                <span>vs {metric.baseline.state ?? metric.baseline.value}</span>
                {#if metric.change != null}<span
                    >({metric.change > 0 ? "+" : ""}{metric.change})</span
                  >{/if}
              {/if}
              {#if metric.observed_at}<span
                  >· {formatAge(metric.observed_at, now)}</span
                >{/if}
              {#if metric.stale}<span>· stale</span>{/if}
            </span>
          {/each}
          {#if summary.metricsTruncated}<span>More metrics omitted</span>{/if}
        </span>
      {/if}

      {#if ownerLabel || placeLabel || summary?.due || attention || attentionUnknown}
        <span class="summary__foot" data-summary-foot>
          {#if ownerLabel}<span
              class="summary__owner"
              data-summary-owner
              use:tooltip={{ text: ownerLabel, ifClipped: true }}
              >{ownerLabel}</span
            >{/if}
          {#if placeLabel}<span
              data-summary-place
              use:tooltip={{ text: placeLabel, ifClipped: true }}
              >{placeLabel}</span
            >{/if}
          {#if summary?.due}
            <span class="summary__due" data-summary-due
              >Due <Time value={summary.due} {now} /></span
            >
          {/if}
          {#if density === "header" && openedAt}
            <!-- A page header has room to say how long this has been open,
               which the age badge beside the status does not answer. -->
            <span class="summary__due" data-summary-age
              >Opened <Time value={openedAt} {now} verb="opened" /></span
            >
          {/if}
          {#if attention}
            <span
              class="ui-badge ui-badge--warn summary__badge"
              data-summary-attention={attention.count}
              aria-label={attentionTitle}
              use:tooltip={attentionTitle}
              >{attention.label} · {attentionWaitingLabel}</span
            >
          {:else if attentionUnknown}
            <span
              class="ui-badge ui-badge--neutral summary__badge"
              data-summary-attention-unknown
              use:tooltip={"The bounded ask sample is incomplete. Open asks may be outside the visible sample."}
              >Waiting status unknown</span
            >
          {/if}
        </span>
      {/if}
    {/if}
  </span>
{/if}

<style>
  .summary {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    min-width: 0;
    align-content: start;
  }
  /* One line that wraps, for a table cell or a board card. */
  .summary--row,
  .summary--header,
  .summary--badge {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px 8px;
  }
  .summary__status-line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .summary__badge {
    flex: none;
    gap: 4px;
    /* The badge is never the thing that gets clipped, so it never needs an
       ellipsis: a badge that cannot show its own text is worse than none. */
    white-space: nowrap;
  }
  .summary__glyph {
    font-size: 10px;
    line-height: 1;
  }
  .summary__set,
  .summary__reason,
  .summary__meta,
  .summary__waiting,
  .summary__foot {
    color: var(--fg-muted);
    font-size: 12px;
    min-width: 0;
    max-width: 100%;
  }
  .summary__set {
    overflow-wrap: anywhere;
  }
  .summary__reason {
    flex-basis: 100%;
    font-size: 11px;
  }
  /*
   * A secondary note: the same muted scale as the reason, one step quieter
   * than anything that states the card's status.
   */
  .summary__hints {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 8px;
    flex-basis: 100%;
    min-width: 0;
    color: var(--fg-subtle, var(--fg-muted));
    font-size: 11px;
  }
  .summary__viz {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
  }
  /*
   * One row, one column per step, each the same width. The count of steps
   * comes in as a custom property so the track widths are the grid's job
   * rather than flex rounding's.
   */
  .summary__bar {
    display: grid;
    grid-template-columns: repeat(var(--summary-segments, 1), minmax(0, 1fr));
    gap: 3px;
  }
  .seg {
    height: 8px;
    min-width: 2px;
    border-radius: 2px;
    background: var(--line-strong);
  }
  .seg[data-status="done"] {
    background: var(--ok-text, var(--accent-solid));
  }
  .seg[data-status="active"] {
    background: var(--accent-solid);
  }
  .seg[data-status="blocked"] {
    background: var(--warn-text);
  }
  /* The spine of the plan, shown as weight rather than another colour. */
  .seg--critical {
    box-shadow: inset 0 0 0 1px var(--fg-muted);
  }
  .summary__viz progress {
    width: 100%;
    height: 6px;
    border: 0;
    border-radius: 3px;
    background: var(--bg-soft);
    accent-color: var(--accent-solid);
  }
  .summary__meta,
  .summary__foot {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 3px 8px;
  }
  .summary__count {
    font-variant-numeric: tabular-nums;
  }
  .summary--row .summary__count,
  .summary--header .summary__count {
    color: var(--fg-muted);
    font-size: 12px;
  }
  .summary__waiting {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .summary__partial,
  .summary__shape {
    text-transform: lowercase;
  }
  .summary__next {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  /*
   * An owner and a board name are identities, not sentences: one line each,
   * ellipsised. A board called "Archive of everything nobody owns anymore
   * (0123456789abcdef)" is a real row, and it must not push a card wider than
   * its column — which it does without `min-width: 0` on every flex ancestor
   * as well as on the span itself.
   */
  .summary__owner,
  .summary__foot [data-summary-place] {
    min-width: 0;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /*
   * The three lists: a small label over its rows.
   *
   * This was a two-column grid, which sized its label column to "Recently
   * completed" and left the titles and dates sharing what was left of a 17rem
   * card — enough to wrap "Oct 7" onto two lines. A label is three words read
   * once; the rows are what the card is for, so the rows get the width.
   */
  .summary__steps {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
    font-size: 12.5px;
  }
  .step-label {
    color: var(--fg-subtle, var(--fg-muted));
    font-size: 10px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    line-height: 1.5;
    white-space: nowrap;
  }
  /* Air between groups, never above the first one. */
  .step-label + .step-rows {
    margin-bottom: 4px;
  }
  .step-rows + .step-label {
    margin-top: 4px;
  }
  .step-rows {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  .step-row {
    display: flex;
    align-items: baseline;
    gap: 6px;
    min-width: 0;
    color: var(--fg-muted);
    line-height: 1.4;
  }
  .step-title {
    min-width: 0;
    /* One line per step. A card is a glance; the plan is one click away. */
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .step-flag {
    flex: none;
    color: var(--warn-text);
    font-size: 11px;
  }
  .step-age {
    flex: none;
    margin-left: auto;
    color: var(--fg-subtle, var(--fg-muted));
    font-size: 11px;
    font-variant-numeric: tabular-nums;
    /* "Oct 7" is one token to a reader; it must never break across lines. */
    white-space: nowrap;
  }
  .step-more {
    color: var(--fg-subtle, var(--fg-muted));
    font-size: 11px;
  }
</style>
