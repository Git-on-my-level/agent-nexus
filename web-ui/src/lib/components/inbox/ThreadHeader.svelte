<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    deadlineCue,
    mailboxLabel,
    stampTime,
    waitState,
  } from "$lib/inboxThreadModel.js";
  import { rowKey } from "$lib/inboxThreadModel.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * `desktop`: the bar above the reader (back, crumbs, actions).
   * `mobile`: the crumbs alone, above the title on phones.
   * `status`: the due/waiting line under the title, on every width.
   * @type {{ row: any, now: number, variant?: "desktop" | "mobile" | "status" }}
   */
  let { row, now, variant = "desktop" } = $props();

  const { store, actions, openMenu } = inboxContext();

  const pending = $derived(store.transitions[row.key]);
  const ws = $derived(store.workspace(row.workspaceKey));
  const showWs = $derived(store.workspaces.length > 1 && ws);
  const due = $derived(
    row.mailbox === "done" ? null : deadlineCue(row.decide_by, now),
  );
  const wait = $derived(row.mailbox === "waiting" ? waitState(row, now) : null);
  const hasContext = $derived(Boolean(store.detail?.context));
  const hasLead = $derived(
    Boolean(showWs || row.subject_item?.title || row.spawned_from?.thread_id),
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
    {#if row.subject_item?.title}
      {#if showWs}<Icon name="chevR" class="crumb-sep" />{/if}
      {#if hasContext}
        <button
          class="crumb-link is-initiative"
          type="button"
          title={row.subject_item.title}
          onclick={() => (store.drawer = true)}>{row.subject_item.title}</button
        >
      {:else}
        <span class="crumb-link is-initiative" title={row.subject_item.title}
          >{row.subject_item.title}</span
        >
      {/if}
    {/if}
    {#if row.spawned_from?.thread_id}
      {#if showWs || row.subject_item?.title}<span class="sep">·</span>{/if}
      <button
        class="crumb-link"
        type="button"
        title="Split from {row.spawned_from.subject}"
        onclick={openParent}>Split from {row.spawned_from.subject}</button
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
  {:else if due || wait || (row.mailbox === "snoozed" && row.snoozed_until) || row.mailbox === "done"}
    <p class="thread-status" data-component="ThreadStatus">
      {#if due}
        <span class="crumb-due" class:tone-danger={due.tone === "danger"}
          ><Icon name="clock" />{due.text}</span
        >
      {/if}
      {#if wait}
        {#if due}<span class="sep">·</span>{/if}
        <span class="crumb-state"
          ><i class="dot {wait.dot}"></i>{wait.head}</span
        >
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
        {#if row.mailbox === "inbox" || row.mailbox === "waiting"}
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
