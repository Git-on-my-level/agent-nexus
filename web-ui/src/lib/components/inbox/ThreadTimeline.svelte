<script>
  import Assurance from "./Assurance.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    compactHostLabels,
    parseAgentIdentity,
    shortHost,
  } from "$lib/agentIdentity.js";
  import {
    agentLabel,
    proposalVerb,
    rowKey as makeKey,
    sameTurn,
    stampTime,
    timelineFold,
    waitState,
  } from "$lib/inboxThreadModel.js";
  import { lastHumanMessage } from "$lib/inboxRepeatReply.js";
  import DecisionBanner from "./DecisionBanner.svelte";
  import DecisionBlock from "./DecisionBlock.svelte";
  import MessageItem from "./MessageItem.svelte";
  import RevisionItem from "./RevisionItem.svelte";
  import SummaryFold from "./SummaryFold.svelte";
  import SystemEvent from "./SystemEvent.svelte";
  import { inboxContext } from "./inboxContext.js";

  /** @type {{ row: any, detail: any, now: number, optionsEl?: HTMLElement | null }} */
  let { row, detail, now, optionsEl = $bindable(null) } = $props();

  const { draftFromTimeline, store, actions, me, links, ui } = inboxContext();

  const ws = $derived(store.workspace(row.workspaceKey));
  const slugs = $derived({
    organizationSlug: ws?.organizationSlug ?? "",
    workspaceSlug: ws?.workspaceSlug ?? "",
  });
  const entries = $derived(detail?.entries ?? []);
  const fold = $derived(
    timelineFold(entries, Boolean(store.expanded[row.key])),
  );
  const shown = $derived(entries.slice(fold.start));
  const decisions = $derived(
    new Map(
      entries
        .filter((e) => e.kind === "decision" && e.proposal_event_id)
        .map((e) => [e.proposal_event_id, e]),
    ),
  );
  const pending = $derived(store.pending[row.key] ?? []);
  // One agent talking in its own thread: the header already says where it
  // runs, so its bylines skip the host tag. Anyone else shows theirs.
  const agentIds = $derived(
    new Set(
      entries
        .filter((e) => e.actor && e.actor.kind !== "human")
        .map((e) => e.actor.id),
    ),
  );
  // One label set for every byline, so two hosts never read the same.
  const peers = $derived(
    compactHostLabels(
      entries
        .map((e) => e.actor)
        .filter((a) => a && a.kind !== "human" && a.kind !== "system"),
    ),
  );
  const showHost = (actor) =>
    !(agentIds.size <= 1 && actor?.id && actor.id === row.owner_agent?.id);
  const firstMessageId = $derived(
    entries.find((e) => e.kind === "message")?.id,
  );
  const wait = $derived(row.mailbox === "waiting" ? waitState(row, now) : null);
  // A failed wake reads under the reply it failed to deliver; when that
  // reply is folded out of view, at the end of the thread.
  const wakeFailed = $derived(
    row.mailbox === "waiting" && row.delivery?.state === "failed",
  );
  const lastReplyId = $derived(
    wakeFailed ? (lastHumanMessage(shown)?.id ?? "") : "",
  );
  const banner = $derived(
    store.banner?.key === row.key && !store.banner?.proposalId
      ? store.banner
      : null,
  );

  const proposals = $derived(
    new Map(entries.filter((e) => e.kind === "proposal").map((e) => [e.id, e])),
  );
  /** Decisions promoted in this session: the link becomes a quiet note. */
  const promoted = $derived(ui.promoted ?? {});

  /** Open the inline ruling form; the href stays as the no-JS fallback. */
  function promote(event, entry) {
    const proposal = proposals.get(entry.proposal_event_id);
    const draft = draftFromTimeline(entry, proposal);
    if (!draft || event.metaKey || event.ctrlKey || event.shiftKey) return;
    event.preventDefault();
    const requester = proposal?.actor
      ? parseAgentIdentity(proposal.actor).name
      : "";
    // Core keys a `not_a_decision` ruling by the ask's requester actor.
    const requesterId = String(
      proposal?.requester_actor_id || proposal?.actor?.id || "",
    );
    ui.promote = {
      rowKey: row.key,
      decisionId: entry.id,
      draft,
      requester,
      requesterId,
    };
    store.modal = "promote";
  }

  function openThread(threadId) {
    store.resetView();
    store.select(makeKey(row.workspaceKey, threadId));
  }
</script>

<div class="thread">
  {#if detail?.entries_truncated}
    <button
      class="summary-fold"
      type="button"
      data-load-earlier
      disabled={Boolean(store.loadingOlder?.[row.key])}
      onclick={() => void store.loadEarlierEntries(row.key)}
    >
      <span class="summary-fold-text">Older history is not loaded yet</span>
      <span class="summary-fold-toggle">
        {#if store.loadingOlder?.[row.key]}Loading earlier…{:else}Load earlier<Icon name="chevU" />{/if}
      </span>
    </button>
  {/if}

  {#if fold.collapsible}
    <SummaryFold
      summary={detail?.summary_text ?? row.summary_text ?? ""}
      hidden={fold.hidden}
      open={Boolean(store.expanded[row.key])}
      onToggle={() => store.toggleExpanded(row.key)}
    />
  {/if}

  {#each shown as entry, i (entry.id ?? i)}
    {#if entry.kind !== "proposal"}<Assurance {entry} />{/if}
    {#if entry.kind === "message"}
      <MessageItem
        {entry}
        {now}
        {me}
        {...slugs}
        what={sameTurn(entry, shown[i + 1]) ? proposalVerb(shown[i + 1]) : ""}
        showHost={showHost(entry.actor)}
        {peers}
        subject={entry.id && entry.id === firstMessageId
          ? (detail?.thread?.subject ?? row.subject ?? "")
          : ""}
      />
    {:else if entry.kind === "note"}
      <MessageItem {entry} {now} {me} {...slugs} note {peers} />
    {:else if entry.kind === "revise"}
      <RevisionItem
        {entry}
        {now}
        {...slugs}
        showHost={showHost(entry.actor)}
        {peers}
      />
    {:else if entry.kind === "proposal"}
      <DecisionBlock
        {entry}
        rowKey={row.key}
        {now}
        {...slugs}
        continued={i > 0 && sameTurn(shown[i - 1], entry)}
        showHost={showHost(entry.actor)}
        {peers}
        owner={detail?.thread?.owner_agent ?? row.owner_agent ?? null}
        subject={detail?.thread?.subject ?? row.subject ?? ""}
        decision={decisions.get(entry.id) ?? null}
        bind:optionsEl
      />
    {:else if entry.kind === "decision"}
      <div
        class="system-event is-decided"
        data-component="SystemEvent"
        data-subtype="decided"
      >
        <Icon name="done" />
        <span>
          {entry.actor?.kind === "human" || !entry.actor
            ? "You"
            : agentLabel(entry.actor)} chose
          <b>{entry.chosen_text}</b>
          {#if entry.comment}<q class="decision-comment" data-decision-comment
              >{entry.comment}</q
            >{/if}
          {#if entry.ruling_ref}<span class="system-event-sub"
              >· under {entry.ruling_ref}</span
            >{/if}
          {#if promoted[entry.id]}
            <span class="system-event-sub" data-promoted
              >· now a standing ruling</span
            >
          {:else if entry.can_promote_ruling && links.promoteRuling}
            <a
              class="system-event-action"
              href={links.promoteRuling(entry, row)}
              data-promote-ruling
              onclick={(event) => promote(event, entry)}
              >Promote to standing ruling</a
            >
          {/if}
        </span>
        <time datetime={entry.created_at}
          >{stampTime(entry.created_at, now)}</time
        >
      </div>
    {:else}
      <SystemEvent {entry} {now} onOpenThread={openThread} />
    {/if}
  {/each}

  {#each pending as p (p.id)}
    <MessageItem
      entry={{
        kind: "message",
        body: p.body,
        actor: { kind: "human" },
        created_at: "",
      }}
      {now}
      {me}
      {...slugs}
      note={p.action === "note"}
      pending={p}
      onRetry={p.state === "failed"
        ? () =>
            void actions.retryPending(row.key, p.id, {
              asNew: Boolean(p.expired),
            })
        : undefined}
      onEdit={p.state === "failed" &&
      ["reply", "note"].includes(p.action) &&
      !p.uncertain
        ? () => actions.editFailed(row.key, p.id)
        : undefined}
    />
  {/each}


  {#if wait && wait.dot === "is-live" && !pending.length}
    <SystemEvent
      {now}
      live={{
        name: parseAgentIdentity(row.owner_agent ?? {}).name,
        host: shortHost(row.owner_agent?.host),
        since: wait.since,
        waking: Boolean(wait.waking),
      }}
    />
  {/if}

  {#if banner}<DecisionBanner {banner} />{/if}
</div>
