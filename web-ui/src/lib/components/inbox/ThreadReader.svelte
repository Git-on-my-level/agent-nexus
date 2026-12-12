<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tick } from "svelte";
  import { LONG_SUBJECT, openProposal } from "$lib/inboxThreadModel.js";
  import { decisionOptions } from "$lib/inboxDecisionModel.js";
  import InboxZero from "./InboxZero.svelte";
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

  export function jumpToDecision() {
    const reduced = globalThis.matchMedia?.(
      "(prefers-reduced-motion: reduce)",
    ).matches;
    optionsEl?.scrollIntoView({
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
        {:else}
          <p class="inbox-zero-sub">Loading threads…</p>
        {/if}
      </div>
    </div>
  {:else}
    <ThreadHeader {row} {now} />
    <div class="thread-scroll" bind:this={scroller}>
      <div class="reading-col">
        <ThreadHeader {row} {now} variant="mobile" />
        <h1
          class="thread-title"
          class:is-long={(row.subject ?? "").length > LONG_SUBJECT}
          title={(row.subject ?? "").length > LONG_SUBJECT
            ? row.subject
            : undefined}
        >
          {row.subject}
        </h1>
        <ThreadHeader {row} {now} variant="status" />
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
          <p class="reader-note" aria-busy="true">Loading the conversation…</p>
        {/if}
      </div>
    </div>
    {#key row.key}
      <ThreadComposer
        {row}
        hasProposal={Boolean(proposal) &&
          store.picks[proposal?.id] === undefined}
        decisionVisible={ui.decisionVisible}
        onJump={jumpToDecision}
        bind:input={composerInput}
      />
    {/key}
  {/if}
</main>
