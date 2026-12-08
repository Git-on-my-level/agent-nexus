<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    agentName,
    proposalVerb,
    rowKey as makeKey,
    sameTurn,
    stampTime,
    timelineFold,
    waitState,
  } from "$lib/inboxThreadModel.js";
  import DecisionBanner from "./DecisionBanner.svelte";
  import DecisionBlock from "./DecisionBlock.svelte";
  import MessageItem from "./MessageItem.svelte";
  import SummaryFold from "./SummaryFold.svelte";
  import SystemEvent from "./SystemEvent.svelte";
  import { inboxContext } from "./inboxContext.js";

  /** @type {{ row: any, detail: any, now: number, optionsEl?: HTMLElement | null }} */
  let { row, detail, now, optionsEl = $bindable(null) } = $props();

  const { store, actions, me, links } = inboxContext();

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
  const wait = $derived(row.mailbox === "waiting" ? waitState(row, now) : null);
  const banner = $derived(
    store.banner?.key === row.key && !store.banner?.proposalId
      ? store.banner
      : null,
  );

  function openThread(threadId) {
    store.resetView();
    store.select(makeKey(row.workspaceKey, threadId));
  }
</script>

<div class="thread">
  {#if fold.collapsible}
    <SummaryFold
      summary={detail?.summary_text ?? row.summary_text ?? ""}
      hidden={fold.hidden}
      open={Boolean(store.expanded[row.key])}
      onToggle={() => store.toggleExpanded(row.key)}
    />
  {/if}

  {#each shown as entry, i (entry.id ?? i)}
    {#if entry.kind === "message"}
      <MessageItem
        {entry}
        {now}
        {me}
        {...slugs}
        what={sameTurn(entry, shown[i + 1]) ? proposalVerb(shown[i + 1]) : ""}
      />
    {:else if entry.kind === "proposal"}
      <DecisionBlock
        {entry}
        rowKey={row.key}
        {now}
        {...slugs}
        continued={i > 0 && sameTurn(shown[i - 1], entry)}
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
            : agentName(entry.actor)} chose
          <b>{entry.chosen_text}</b>
          {#if entry.ruling_ref}<span class="system-event-sub"
              >· under {entry.ruling_ref}</span
            >{/if}
          {#if entry.can_promote_ruling && links.promoteRuling}
            <a
              class="system-event-action"
              href={links.promoteRuling(entry, row)}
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
      pending={p}
      onRetry={p.state === "failed"
        ? () =>
            void actions.retryPending(row.key, p.id, {
              asNew: Boolean(p.expired),
            })
        : undefined}
      onEdit={p.state === "failed" && p.action === "reply"
        ? () => actions.editFailed(row.key, p.id)
        : undefined}
    />
  {/each}

  {#if wait && wait.dot === "is-live" && !pending.length}
    <SystemEvent
      {now}
      live={{
        name: agentName(row.owner_agent),
        host: row.owner_agent?.host,
        since: wait.since,
      }}
    />
  {/if}

  {#if banner}<DecisionBanner {banner} />{/if}
</div>
