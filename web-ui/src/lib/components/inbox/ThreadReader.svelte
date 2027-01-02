<script>
  import { fromAction } from "svelte/attachments";
  import HeadlineText from "$lib/components/ui/HeadlineText.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tick } from "svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import { headline, headlineTip } from "$lib/headline.js";
  import { mootNotice } from "$lib/inboxMoot.js";
  import { openProposal } from "$lib/inboxThreadModel.js";
  import { decisionOptions } from "$lib/inboxDecisionModel.js";
  import { setNoteMode } from "$lib/composerMode.svelte.js";
  import {
    pinnedScrollTop,
    scrollPaddingFor,
    timelineClearance,
  } from "$lib/inboxComposerLayout.js";
  import { overdueCue } from "$lib/inboxFollowUp.js";
  import InboxZero from "./InboxZero.svelte";
  import OverdueNotice from "./OverdueNotice.svelte";
  import ThreadComposer from "./ThreadComposer.svelte";
  import ThreadHeader from "./ThreadHeader.svelte";
  import ThreadTimeline from "./ThreadTimeline.svelte";
  import { inboxContext } from "./inboxContext.js";

  /** @type {{ now: number, composerInput?: HTMLTextAreaElement | null }} */
  let { now, composerInput = $bindable(null) } = $props();

  const { store, ui, links } = inboxContext();

  const row = $derived(store.selectedRow);
  const detail = $derived(store.detail);
  const proposal = $derived(openProposal(detail?.entries));
  // A paragraph-long subject reads as its first sentence; the rest is one
  // hover away and in the body.
  const title = $derived(headline(row?.subject));
  // An open proposal another decision may have answered: say why, and link
  // the deciding note or ruling.
  const moot = $derived(
    row?.mailbox === "done" ? null : mootNotice(detail?.thread ?? row),
  );
  // A follow-up core returned because the agent did not answer in time.
  const overdue = $derived(overdueCue(row));
  // A cached (slow, starting) workspace: say why the thread takes a while.
  const slowWorkspace = $derived(
    Boolean(row) &&
      !detail &&
      !store.detailError &&
      (store.detailRetrying ||
        store.perWorkspace[row.workspaceKey]?.source === "cached"),
  );
  const waitCopy = $derived(
    slowWorkspace
      ? (links?.workspaceWaitCopy?.(row.workspaceKey) ??
          "This workspace is slow to answer. Still trying…")
      : "",
  );
  const showZero = $derived(
    !ui.mobile &&
      store.loaded &&
      store.mailbox === "inbox" &&
      !store.liveRows.length &&
      !store.hasFilters &&
      (!store.ghost || store.zeroNote),
  );

  let scroller = $state(null);
  // The composer is docked under the timeline and changes height as notices
  // come and go. The timeline reserves room for the jump chip and its fade so
  // the last message and the decision's options never sit under either.
  const awaitingPick = $derived(
    Boolean(proposal) && store.picks[proposal?.id] === undefined,
  );
  const chip = $derived(awaitingPick && row?.mailbox !== "done");
  const clearance = $derived(timelineClearance({ chip }));
  const scrollPad = $derived(scrollPaddingFor({ chip }));

  // A reader at the bottom stays at the bottom when the dock grows.
  $effect(() => {
    const root = scroller;
    if (!root || typeof ResizeObserver !== "function") return;
    let last = root.clientHeight;
    const sizer = new ResizeObserver(() => {
      const next = pinnedScrollTop(
        {
          scrollTop: root.scrollTop,
          scrollHeight: root.scrollHeight,
          clientHeight: root.clientHeight,
        },
        last,
      );
      last = root.clientHeight;
      if (next === null) return;
      if (typeof root.scrollTo === "function")
        root.scrollTo({ top: next, behavior: "instant" });
      else root.scrollTop = next;
    });
    sizer.observe(root);
    return () => sizer.disconnect();
  });
  let optionsEl = $state(null);
  const opened = { key: "" };

  // Whether the open decision's options are on screen. Drives the jump chip
  // and keeps number keys from picking an option the reader cannot see.
  $effect(() => {
    const target = optionsEl;
    const root = scroller;
    ui.decisionVisible = true;
    ui.optionCount = proposal ? decisionOptions(proposal).length : 0;
    if (
      !target ||
      !root ||
      !proposal ||
      typeof IntersectionObserver === "undefined"
    )
      return;
    const observer = new IntersectionObserver(
      ([entry]) => {
        ui.decisionVisible =
          entry.isIntersecting && entry.intersectionRatio >= 0.6;
      },
      { root, threshold: [0, 0.6, 1] },
    );
    observer.observe(target);
    return () => observer.disconnect();
  });

  // A newly opened thread starts at the top; a refresh keeps the position.
  $effect(() => {
    const key = row?.key ?? "";
    if (key !== opened.key && scroller) {
      opened.key = key;
      void tick().then(() => scroller && (scroller.scrollTop = 0));
    }
  });

  export function focusAnswer(options) {
    const option = scroller?.querySelector(
      ':is(.decision-options, .ask-checklist) [role="radio"]:not(:disabled)',
    );
    (option ?? composerInput)?.focus(options);
  }

  export function jumpToDecision() {
    const reduced = globalThis.matchMedia?.(
      "(prefers-reduced-motion: reduce)",
    ).matches;
    optionsEl?.scrollIntoView?.({
      block: "center",
      behavior: reduced ? "auto" : "smooth",
    });
  }
</script>

<main class="reader" aria-label="Thread" data-component="ThreadReader">
  {#if showZero}
    <InboxZero {now} />
  {:else if !row}
    <div class="inbox-zero reader-empty">
      <div class="inbox-zero-in">
        {#if store.loaded}
          <Icon name="inbox" />
          <p class="inbox-zero-sub">Select a thread to read it here.</p>
          <p class="reader-empty-hint">
            <kbd>j</kbd> <kbd>k</kbd> to move · <kbd>?</kbd> for shortcuts
          </p>
        {:else if store.error && !store.loading}
          <!-- The list says what failed and offers Try again; never a
               skeleton that spins for good. -->
          <p class="inbox-zero-sub">Nothing to read until threads load.</p>
        {:else}
          <div class="reader-skeleton" aria-busy="true" data-reader-loading>
            <span class="sr-only">Loading threads…</span>
            <i class="skeleton-line is-title" aria-hidden="true"></i>
            <i class="skeleton-line" aria-hidden="true"></i>
            <i class="skeleton-line is-short" aria-hidden="true"></i>
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <ThreadHeader {row} {now} />
    <div
      class="thread-scroll"
      bind:this={scroller}
      style:padding-bottom="{clearance}px"
      style:scroll-padding-bottom="{scrollPad}px"
      data-clearance={clearance}
    >
      <div class="reading-col">
        <ThreadHeader {row} {now} variant="mobile" />
        <h1
          class={["thread-title clamp", { "is-long": title.cut }]}
          {@attach fromAction(tooltip, () => headlineTip(title))}
        >
          <HeadlineText h={title} />
        </h1>
        <ThreadHeader {row} {now} variant="status" />
        {#if overdue}
          <OverdueNotice
            {row}
            {overdue}
            canDecide={awaitingPick && ui.optionCount > 0}
            onNudge={() => {
              setNoteMode(row.key, false);
              composerInput?.focus();
            }}
            onDecide={() => {
              jumpToDecision();
              focusAnswer({ preventScroll: true });
            }}
          />
        {/if}
        {#if moot}
          <p class="reader-note is-moot" role="note" data-possibly-moot>
            <strong>Possibly moot:</strong>
            {moot.reason}.
            {#if moot.ref && links?.subject?.(moot.ref, row?.workspaceKey)}
              <a href={links.subject(moot.ref, row?.workspaceKey)}
                >See {moot.label}</a
              >
            {:else if moot.ref}
              <code>{moot.ref}</code>
            {/if}
          </p>
        {/if}
        {#if detail}
          <ThreadTimeline {row} {detail} {now} bind:optionsEl />
        {:else if store.detailError}
          <p class="reader-note is-error" role="alert">
            {store.detailError}<br />
            <button
              class="btn btn-sm"
              type="button"
              onclick={() => void store.loadDetail(row.key)}>Try again</button
            >
          </p>
        {:else}
          {#if waitCopy}<p class="reader-note reader-wait" role="status">
              {waitCopy}
            </p>{/if}
          <div
            class="reader-skeleton is-thread"
            aria-busy="true"
            data-reader-loading
          >
            <span class="sr-only">Loading the conversation…</span>
            {#each [0, 1] as i (i)}
              <div class="skeleton-message" aria-hidden="true">
                <i class="skeleton-avatar"></i>
                <div>
                  <i class="skeleton-line is-meta"></i>
                  <i class="skeleton-line"></i>
                  <i class="skeleton-line is-short"></i>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
    {#key row.key}
      <ThreadComposer
        {row}
        hasProposal={awaitingPick}
        decisionVisible={ui.decisionVisible}
        onJump={jumpToDecision}
        bind:input={composerInput}
      />
    {/key}
  {/if}
</main>
