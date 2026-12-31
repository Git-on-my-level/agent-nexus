<script>
  import { fromAction } from "svelte/attachments";
  import HeadlineText from "$lib/components/ui/HeadlineText.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import { headline, headlineTip } from "$lib/headline.js";
  import {
    deadlineCue,
    agentLabel,
    mailboxLabel,
    presenceOf,
    stampTime,
    waitState,
  } from "$lib/inboxThreadModel.js";
  import { rowKey } from "$lib/inboxThreadModel.js";
  import { subjectCrumb } from "$lib/inboxDecisionModel.js";
  import { waitReceipt } from "$lib/inboxWaitReceipt.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * `desktop`: the bar above the reader (back, crumbs, actions).
   * `mobile`: the crumbs alone, above the title on phones.
   * `status`: the due/waiting line under the title, on every width.
   * @type {{ row: any, now: number, variant?: "desktop" | "mobile" | "status" }}
   */
  let { row, now, variant = "desktop" } = $props();

  const { store, actions, openMenu, links, ui } = inboxContext();

  const pending = $derived(store.transitions[row.key]);
  const ws = $derived(store.workspace(row.workspaceKey));
  const showWs = $derived(store.workspaces.length > 1 && ws);
  const due = $derived(
    row.mailbox === "done" ? null : deadlineCue(row.decide_by, now),
  );
  // The Waiting receipt already says this; in the Inbox, say plainly
  // whether anything can reach the agent.
  const presence = $derived(
    row.owner_agent && row.mailbox === "inbox"
      ? presenceOf(row.owner_agent)
      : null,
  );
  const wait = $derived(row.mailbox === "waiting" ? waitState(row, now) : null);
  const receipt = $derived(wait ? waitReceipt(row, now) : null);
  // A verified run on this thread's wake links to the agent's run detail.
  const runHref = $derived.by(() => {
    const run = receipt?.run;
    if (!run) return "";
    if (links.run) return links.run(run, row.workspaceKey);
    return links.subject
      ? links.subject(`run:${run.runId}`, row.workspaceKey)
      : "";
  });
  const hasContext = $derived(
    Boolean(!links.externalOnly && store.detail?.context),
  );
  // The initiative crumb reads even when the detail has no context yet.
  const crumb = $derived(
    subjectCrumb(row, store.details[row.key]?.detail ?? null),
  );
  const crumbTitle = $derived(headline(crumb?.title));
  const parentTitle = $derived(headline(row.spawned_from?.subject));
  const crumbHref = $derived(
    crumb && links.subject ? links.subject(crumb.ref, row.workspaceKey) : "",
  );
  const hasLead = $derived(
    Boolean(showWs || crumb || row.spawned_from?.thread_id),
  );

  function openParent() {
    const key = rowKey(row.workspaceKey, row.spawned_from.thread_id);
    store.resetView();
    store.select(key);
  }
</script>

{#snippet crumbs(cls)}
  <!-- Line 1: where the thread lives. The initiative title is the crumb
       that matters, so it keeps at least 12ch and the rest give way. -->
  <div class="thread-crumbs {cls}">
    {#if showWs}
      <span class="ws-tag">
        <i class="ws-dot" style="background: var(--ws-{ws.hue})"></i>
        <span translate="no">{ws.label}</span>
      </span>
    {/if}
    {#if crumb}
      {#if showWs}<Icon name="chevR" class="crumb-sep" />{/if}
      {#if hasContext}
        <button
          class="crumb-link is-initiative"
          type="button"
          {@attach fromAction(tooltip, () => headlineTip(crumbTitle))}
          data-subject-ref={crumb.ref}
          onclick={() => (store.drawer = true)}
          ><HeadlineText h={crumbTitle} /></button
        >
      {:else if crumbHref}
        <a
          class="crumb-link is-initiative"
          href={crumbHref}
          title={crumb.ref}
          data-subject-ref={crumb.ref}><HeadlineText h={crumbTitle} /></a
        >
      {:else}
        <span class="crumb-link is-initiative" title={crumb.ref}
          ><HeadlineText h={crumbTitle} /></span
        >
      {/if}
    {/if}
    {#if row.spawned_from?.thread_id}
      {#if showWs || crumb}<span class="sep">·</span>{/if}
      <button
        class="crumb-link"
        type="button"
        {@attach fromAction(tooltip, () => ({
          text: `Split from ${parentTitle.full}`,
          ifClipped: !parentTitle.cut,
        }))}
        onclick={openParent}>Split from <HeadlineText h={parentTitle} /></button
      >
    {/if}
  </div>
{/snippet}

{#snippet status()}
  <!-- Line 2, under the title: about the thread, not navigation. -->
  {#if pending}
    <p class="thread-status" role="status">
      {pending.text}
      {#if pending.retry && store.banner?.key !== row.key}
        <button class="text-btn" type="button" onclick={pending.retry}
          >Retry</button
        >
      {/if}
    </p>
  {:else if due || wait || presence || (row.mailbox === "snoozed" && row.snoozed_until) || row.mailbox === "done"}
    <p class="thread-status" data-component="ThreadStatus">
      {#if due}
        <span class={["crumb-due", { "tone-danger": due.tone === "danger" }]}
          ><Icon name="clock" />{due.text}</span
        >
      {/if}
      {#if presence}
        {#if due}<span class="sep">·</span>{/if}
        <span
          class="crumb-note thread-presence"
          data-presence={row.owner_agent.wake_state || "offline"}
          ><i class="dot {presence.dot}" aria-hidden="true"></i><span
            translate="no">{agentLabel(row.owner_agent)}</span
          >
          {presence.label}</span
        >
      {/if}
      {#if wait}
        {#if due}<span class="sep">·</span>{/if}
        <span
          class={[
            "receipt-pill",
            {
              "tone-ok": receipt.tone === "ok",
              "tone-warn": receipt.tone === "warn",
              "tone-danger": receipt.tone === "danger",
            },
          ]}
          data-receipt={receipt.kind}
          title={receipt.title}
          ><i class="dot {wait.dot}" aria-hidden="true"
          ></i>{receipt.label}</span
        >
        <span
          class="crumb-state"
          data-wait-state={wait.unavailable
            ? "unavailable"
            : wait.elsewhere
              ? "elsewhere"
              : undefined}>{wait.head}</span
        >
        {#if receipt.observedAt}
          <span class="sep">·</span><time
            class="crumb-note receipt-observed"
            datetime={receipt.observedAt}
            title="Last observed {receipt.observed}"
            >seen {stampTime(receipt.observedAt, now)}</time
          >
        {/if}
        {#if runHref}
          <a
            class="text-btn receipt-run"
            href={runHref}
            data-action="open-run"
            title="Open this run on the agent’s page"
            ><Icon name="run" />View run</a
          >
        {/if}
        {#if wait.reason && (wait.elsewhere || wait.unavailable)}
          <span class="sep">·</span><span class="crumb-note" data-wait-reason
            >{wait.reason}</span
          >
        {/if}
      {:else if row.mailbox === "snoozed" && row.snoozed_until}
        {#if due}<span class="sep">·</span>{/if}
        <span class="crumb-state"
          >Snoozed until {stampTime(row.snoozed_until, now)}</span
        >
      {:else if row.mailbox === "done"}
        {#if due}<span class="sep">·</span>{/if}
        <span class="crumb-state">Resolved</span>
      {/if}
    </p>
  {/if}
{/snippet}

{#if variant === "mobile"}
  {#if hasLead}{@render crumbs("mobile-only")}{/if}
{:else if variant === "status"}
  {@render status()}
{:else}
  <header class="thread-header" data-component="ThreadHeader">
    <div class="thread-header-in reading-col">
      <button
        class="tool-btn thread-back"
        type="button"
        aria-label="Back to {mailboxLabel(store.mailbox)}"
        onclick={() => {
          store.reading = false;
          store.ghost = null;
          store.banner = null;
        }}
      >
        <Icon name="chevL" /><span>{mailboxLabel(store.mailbox)}</span>
      </button>
      {@render crumbs("desktop-only")}
      <span class="spacer"></span>
      <div class="thread-actions">
        {#if ["inbox", "waiting", "fyi"].includes(row.mailbox)}
          <button
            class="tool-btn"
            type="button"
            aria-haspopup="menu"
            aria-expanded="false"
            title="Snooze"
            data-action="snooze"
            onclick={(event) =>
              openMenu("snooze", event.currentTarget, {
                key: row.key,
                align: "right",
              })}
          >
            <Icon name="moon" /><span class="tool-btn-label">Snooze</span>
          </button>
        {:else if row.mailbox === "snoozed"}
          <button
            class="tool-btn"
            type="button"
            title="Move to Inbox"
            onclick={() => void actions.snooze(null, row.key)}
          >
            <Icon name="inboxIn" /><span class="tool-btn-label"
              >Move to Inbox</span
            >
          </button>
        {/if}
        {#if row.mailbox === "done"}
          <button
            class="tool-btn"
            type="button"
            title="Reopen"
            onclick={() => void actions.reopen(row.key)}
          >
            <Icon name="inboxIn" /><span class="tool-btn-label">Reopen</span>
          </button>
        {:else}
          <button
            class="tool-btn"
            type="button"
            title="Resolve"
            onclick={() => void actions.resolve(row.key)}
          >
            <Icon name="check" /><span class="tool-btn-label">Resolve</span>
          </button>
        {/if}
        <button
          class="tool-btn is-icon shortcuts-toggle"
          type="button"
          aria-label="Keyboard shortcuts"
          aria-expanded={Boolean(ui?.shortcuts)}
          title="Keyboard shortcuts (?)"
          data-shortcuts-toggle
          onclick={() => ui && (ui.shortcuts = !ui.shortcuts)}
        >
          <Icon name="keyboard" />
        </button>
        <button
          class="tool-btn is-icon"
          type="button"
          aria-label="More actions"
          aria-haspopup="menu"
          aria-expanded="false"
          onclick={(event) =>
            openMenu("thread-more", event.currentTarget, {
              key: row.key,
              align: "right",
            })}
        >
          <Icon name="more" />
        </button>
      </div>
    </div>
  </header>
{/if}
