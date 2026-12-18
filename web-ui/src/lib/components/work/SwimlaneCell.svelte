<script>
  /**
   * One state column of one swimlane: the reader's asks, then cards, three
   * at a time with "+ N more" for the rest. Each card's Move… waits for a
   * hover or focus (always shown where there is no hover), so a resting
   * board repeats none; titles drop agent codes and slugs (`cardTitle`) and
   * clamp to two lines, the full title in the tooltip. Only what needs the
   * reader is red; a missed promise is a quiet label, not an alarm.
   */
  import { CELL_PREVIEW, CHILD_TONE, cardTitle } from "$lib/swimlanes.js";
  import { childTone, shortCodes } from "$lib/watchRollup.js";

  let {
    column,
    /** `{ kind: "ask", key, title, decision } | { kind: "card", key, child }` */
    rows,
    lane,
    doneEarlier = 0,
    href,
    decisionHref,
    /** Refs with a grouping change still on its way. */
    pending,
    onmove,
  } = $props();

  let open = $state(false);
  let shown = $derived(open ? rows : rows.slice(0, CELL_PREVIEW));
  const isStream = (child) =>
    lane.rollup.workstreams.some((w) => w.ref === child.ref);

  /** A workstream chip's count: "T1 T2 P86 · 9", or the bare count. */
  function streamCount(child) {
    if (!child.rollup) return "workstream";
    const codes = shortCodes(child.rollup);
    return codes ? `${codes} · ${child.rollup.total}` : `${child.rollup.total}`;
  }
</script>

<div
  class="flex min-w-0 flex-col gap-1.5 pt-2 md:px-3 md:py-3 {rows.length
    ? ''
    : 'max-md:hidden'}"
  data-lane-column={column.key}
>
  <span class="text-micro font-medium text-fg-muted md:hidden"
    >{column.heading ?? column.label} · {rows.length}</span
  >
  {#each shown as item (item.key)}
    {#if item.kind === "ask"}
      <a
        class="chip border-danger"
        href={decisionHref(item.decision)}
        title={item.title}
        data-ask-ref={item.decision.ref}
      >
        <span
          class="h-[7px] w-[7px] shrink-0 rounded-full bg-danger"
          aria-hidden="true"
        ></span>
        <span class="clamp min-w-0 flex-[1_1_6rem]">{item.title}</span>
        <span class="chip-n text-danger-text">ask · you</span>
      </a>
    {:else}
      {@const child = item.child}
      <div class="card">
        <a
          class="chip {child.needsViewer ? 'border-danger' : 'border-line'}"
          href={href(child.ref)}
          title={child.title}
          data-work-ref={child.ref}
        >
          <span
            class="h-[7px] w-[7px] shrink-0 rounded-full {CHILD_TONE[
              childTone(child)
            ]}"
            aria-hidden="true"
          ></span>
          <!-- In a narrow column the label wraps under the title. -->
          <span class="clamp min-w-0 flex-[1_1_6rem]"
            >{cardTitle(child.title)}</span
          >
          {#if child.needsViewer}
            <span class="chip-n text-danger-text">you</span>
          {:else if child.pastPromise}
            <span class="chip-n" data-card-past-promise>past promise</span>
          {:else if isStream(child)}
            <span
              class="chip-n chip-n--codes"
              data-source="computed:initiatives.rollup.workstreams.rollup"
              data-stream-count>{streamCount(child)}</span
            >
          {/if}
        </a>
        <button
          type="button"
          class="move ui-prose-link text-micro"
          disabled={pending.has(child.ref)}
          onclick={() => onmove(child)}
          aria-label={`Move ${child.title}`}
          data-card-move>Move…</button
        >
      </div>
    {/if}
  {/each}
  {#if rows.length > CELL_PREVIEW}
    <button
      type="button"
      class="self-start text-micro text-accent-text hover:underline"
      aria-expanded={open}
      onclick={() => (open = !open)}
      data-cell-more
      >{open ? "Show less" : `+ ${rows.length - CELL_PREVIEW} more`}</button
    >
  {/if}
  {#if column.key === "done" && doneEarlier}
    <span
      class="text-micro text-fg-muted"
      data-source="computed:initiatives.rollup.children.done_at"
      data-lane-done-earlier>{doneEarlier} done earlier</span
    >
  {:else if !rows.length}
    <span class="hidden text-micro text-fg-muted md:block" aria-hidden="true"
      >—</span
    >
  {/if}
</div>

<style>
  .chip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 7px;
    min-height: 2.25rem;
    padding: 6px 8px;
    border-width: 1px;
    border-radius: 8px;
    background: var(--bg-soft);
    color: var(--fg);
    font-size: 12.5px;
    line-height: 1.3;
  }
  .chip:hover {
    background: var(--panel-hover);
  }
  .card {
    position: relative;
  }
  /* Over the card's corner, on hover or focus only. */
  @media (hover: hover) {
    .move {
      position: absolute;
      top: 4px;
      right: 6px;
      padding: 0 4px;
      border-radius: 4px;
      background: var(--panel);
      opacity: 0;
      /* Invisible at rest, so it must not take the card's clicks either. */
      pointer-events: none;
    }
    .card:hover .move,
    .card:focus-within .move {
      opacity: 1;
      pointer-events: auto;
    }
  }
  .chip-n {
    margin-left: auto;
    flex: none;
    font-size: 11px;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  /* A workstream's codes can outgrow a narrow column: they shrink and wrap
     inside the chip, right-aligned, rather than spill past its edge. */
  .chip-n--codes {
    flex: 0 1 auto;
    min-width: 0;
    max-width: 100%;
    white-space: normal;
    overflow-wrap: anywhere;
    text-align: right;
  }
</style>
