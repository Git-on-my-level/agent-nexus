<script>
  import { tooltip } from "$lib/actions/tooltip.js";
  import SignalBadge from "./SignalBadge.svelte";
  import WorkSummary from "$lib/components/WorkSummary.svelte";
  import ActorLabel from "$lib/components/ActorLabel.svelte";
  import Dot from "$lib/components/page/Dot.svelte";
  import {
    isNexusOwned,
    workKey,
    workFreshness,
  } from "$lib/work/presentation.js";
  import { formatTimestamp, formatAbsoluteDateTime } from "$lib/time/format.js";
  import { deadlineCue } from "$lib/inboxThreadModel.js";
  import { isRawAgentId } from "$lib/agentIdentity.js";

  /**
   * The Initiatives list: hairline rows, no bordered table. One row reads
   * status dot · title (and who is next) · health · workflow state · steps
   * · owner · due · last checked. Every column after the title has a fixed
   * width, so each one lines up down the whole list however long its text
   * is in any one row. Below 768px it is the Inbox's two-line row: the
   * title, then health and the last read.
   *
   * The health pill is the computed status (`WorkSummary`), not the stored
   * phase, so this list cannot call a card "In progress" while the Overview
   * calls it blocked; the stored phase reads beside it in its own column.
   */
  let {
    rows = [],
    now = Date.now(),
    multipleBoards = false,
    truncated = false,
    showClosed = false,
    closedHref = "",
    closedLabel = "",
    hasClosed = false,
    href,
    prefetch,
    summaryOf,
    ownerCellFor,
    boardLabel,
  } = $props();

  // "Last checked" means "last read from the source"; a task created here has
  // no source, so the column exists only when a source-backed task is in view.
  let anySourced = $derived(rows.some((work) => !isNexusOwned(work)));
  let anyDue = $derived(rows.some((work) => work?.due_at));
  // Each row is its own grid, so a content-sized track would size per row
  // and the right-hand columns would wander. Fixed tracks line them up.
  let template = $derived(
    [
      "20px",
      "minmax(0, 1fr)",
      "116px",
      "96px",
      "54px",
      "120px",
      anyDue ? "72px" : "",
      anySourced ? "84px" : "",
    ]
      .filter(Boolean)
      .join(" "),
  );

  const DOT_TONES = { danger: "danger", warn: "warn", ok: "accent" };

  function nextActorLabel(work) {
    if (!work?.next_actor) return "";
    // The same cell the Owner column uses, so one row does not call the
    // same agent two things. A pending cell stays blank rather than
    // painting a directory name the roster may replace.
    const cell = ownerCellFor(work.next_actor);
    if (!cell || cell.pending) return "";
    // A raw machine id says nothing a reader can act on.
    return isRawAgentId(cell.name) ? "" : cell.name;
  }

  /**
   * The last time we read this task from its source. A task created here has
   * no source to read, so its cell stays empty rather than repeating "created
   * here" down the list.
   */
  function lastChecked(work, tick = now) {
    // `tick` is the page's 30s clock: naming it here is what makes the
    // relative labels recompute when it advances.
    void tick;
    const observed = work?.freshness?.last_observed_at;
    if (observed)
      return {
        text: formatTimestamp(observed),
        title: formatAbsoluteDateTime(observed),
        datetime: observed,
      };
    if (isNexusOwned(work)) return { text: "", title: "", datetime: "" };
    return { text: "never", title: "", datetime: "" };
  }
</script>

{#if !rows.length}
  <p class="py-8 text-center text-sm text-tertiary">
    Nothing open. {closedLabel ? `Closed work: ${closedLabel}.` : ""}
  </p>
{:else}
  <div
    class="work-list"
    role="region"
    aria-label="Initiative table"
    style:--work-cols={template}
  >
    <p class="sr-only">Tracked initiatives, most in need of attention first</p>
    <ul class="pg-list">
      {#each rows as work (workKey(work))}
        {@const checked = lastChecked(work, now)}
        {@const read = workFreshness(work, now)}
        {@const summary = summaryOf(work)}
        {@const due = deadlineCue(work.due_at, now)}
        {@const next = [nextActorLabel(work), work.next_action]
          .filter(Boolean)
          .join(" — ")}
        <li
          class="pg-row is-interactive work-row"
          data-work-row
          data-work-ref={work.ref}
        >
          <span class="pg-row-lead"
            ><Dot tone={DOT_TONES[summary?.status?.tone] ?? ""} /></span
          >
          <span class="work-row-title">
            <a
              class="work-row-link"
              href={href(work)}
              use:tooltip={{
                text: work.title || "Untitled initiative",
                ifClipped: true,
              }}
              onpointerenter={() => prefetch(work)}
              onfocus={() => prefetch(work)}
              >{work.title || "Untitled initiative"}</a
            >
            {#if next || multipleBoards || summary?.attention}
              <span class="work-row-sub">
                {#if summary?.attention}<span
                    class="work-row-asks"
                    data-summary-attention={summary.attention.count}
                    >{summary.attention.label} waiting on you</span
                  >{#if next || multipleBoards}{" · "}{/if}{/if}{[
                  multipleBoards ? boardLabel(work) : "",
                  next,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            {/if}
          </span>
          <span class="work-row-status">
            <WorkSummary {summary} density="badge" title={work.title} {now} />
          </span>
          <span class="work-row-phase" data-work-phase>
            <WorkSummary {summary} density="phase" />
          </span>
          <span
            class="work-row-steps"
            data-summary-progress
            role={summary?.progress ? "img" : undefined}
            aria-label={summary?.progress
              ? `${work.title || "Initiative"}: ${summary.progress.sentence}`
              : undefined}
            title={summary?.progress?.sentence}
            >{summary?.progress?.count ?? "—"}</span
          >
          <span class="work-row-owner">
            <ActorLabel class="max-w-full" cell={ownerCellFor(work.owner)} />
          </span>
          {#if anyDue}
            <span
              class="work-row-due"
              class:is-danger={due?.tone === "danger"}
              class:is-warn={due?.tone === "warn"}
              title={work.due_at
                ? formatAbsoluteDateTime(work.due_at)
                : undefined}>{due?.text ?? ""}</span
            >
          {/if}
          {#if anySourced}
            <span class="work-row-checked">
              {#if read.key === "error"}
                <SignalBadge tone="warn">{read.label}</SignalBadge>
              {:else if checked.datetime}
                <time datetime={checked.datetime} title={checked.title}
                  >{checked.text}</time
                >
              {:else if checked.text}
                {checked.text}
              {/if}
            </span>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}
{#if hasClosed && closedHref}
  <!-- Closed work is one quiet line under the list, not the first rows of it. -->
  <a
    class="pg-fold w-fit"
    href={closedHref}
    aria-expanded={showClosed}
    data-sveltekit-noscroll
    data-sveltekit-keepfocus
    data-work-closed-toggle
    >{showClosed ? `Hide ${closedLabel}` : closedLabel}{truncated
      ? " (and more)"
      : ""}<svg
      class="h-2.5 w-2.5 transition-transform {showClosed ? '-rotate-90' : ''}"
      viewBox="0 0 20 20"
      fill="currentColor"
      aria-hidden="true"><path d="M7 4l7 6-7 6V4z" /></svg
    ></a
  >
{/if}

<style>
  .work-row {
    grid-template-columns: var(--work-cols);
    column-gap: var(--space-14);
    min-height: 44px;
  }
  .work-row-title {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .work-row-link {
    font-size: var(--text-ui);
    font-weight: var(--weight-medium);
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .work-row-link:hover {
    text-decoration: underline;
    text-decoration-color: var(--border-default);
    text-underline-offset: 3px;
  }
  .work-row-sub {
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .work-row-asks {
    color: var(--status-warn);
    font-weight: var(--weight-medium);
  }
  .work-row-status {
    min-width: 0;
    overflow: hidden;
  }
  .work-row-phase {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--text-secondary);
  }
  .work-row-steps {
    font-size: var(--text-xs);
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    text-align: right;
  }
  .work-row-owner {
    min-width: 0;
    overflow: hidden;
    font-size: var(--text-sm);
  }
  .work-row-due,
  .work-row-checked {
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    text-align: right;
  }
  .work-row-due.is-warn {
    color: var(--status-warn);
  }
  .work-row-due.is-danger {
    color: var(--status-danger);
  }

  /* The phone row: title, then status and the last read on one line. */
  @media (max-width: 767px) {
    .work-row {
      /* The last read keeps its own width; a long status gives way first. */
      grid-template-columns: 20px minmax(0, max-content) minmax(
          max-content,
          1fr
        );
      row-gap: var(--space-2);
      align-items: start;
    }
    .work-row :global(.pg-row-lead) {
      grid-row: 1;
      padding-top: 5px;
    }
    .work-row-title {
      grid-column: 2 / -1;
    }
    .work-row-status {
      grid-column: 2;
      grid-row: 2;
    }
    .work-row-checked {
      grid-column: 3;
      grid-row: 2;
      align-self: center;
    }
    .work-row-owner,
    .work-row-phase,
    .work-row-steps,
    .work-row-due,
    .work-row-sub {
      display: none;
    }
  }
</style>
