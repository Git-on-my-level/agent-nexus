<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import { goto, preloadData } from "$app/navigation";
  import AppRail from "$lib/components/layout/AppRail.svelte";
  import WorkspaceSwitcher from "$lib/components/layout/WorkspaceSwitcher.svelte";
  import AgentsNavCount from "$lib/components/agents/AgentsNavCount.svelte";
  import {
    MAILBOX_META,
    MAILBOX_ORDER,
    workspaceStateLabel,
  } from "$lib/inboxThreadModel.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * The Inbox's rail: the shared AppRail in live mode. Mailboxes are live
   * store buttons; Watch and the other destinations are links, so the
   * chrome is the same one every other page shows.
   *
   * A workspace's own Inbox heads the rail with the same workspace switcher
   * as every other page (`links.switcher`). The cross-workspace Inbox has no
   * one workspace to name; its Workspaces section scopes the list, and a
   * scoped workspace gets one link into its own pages (`links.openWorkspace`).
   */
  let { canCompose } = $props();
  const { store, openMenu, links, me, ui } = inboxContext();

  const live = $derived(store.counts.waiting_active > 0);
  const showWorkspaces = $derived(store.workspaces.length > 1);
  const nav = $derived(
    (
      links.nav ??
      (links.watch
        ? [{ label: "Watch", href: links.watch, icon: "eye", tour: "watch" }]
        : [])
    ).map((item) => ({ ...item, active: false })),
  );

  function pickMailbox(mailbox) {
    store.railOpen = false;
    void store.setMailbox(mailbox, { autoSelect: !ui.mobile });
  }

  function pickScope(key) {
    store.railOpen = false;
    void store.setScope(key, { autoSelect: !ui.mobile });
  }

  const PICKER_ID = "inbox-workspace-picker";
  let pickerOpen = $state(false);
  function pickWorkspace(ws) {
    pickerOpen = false;
    void goto(links.switcher.href(ws));
  }
  function preloadWorkspace(ws) {
    if (!ws._loadFailed)
      void preloadData(links.switcher.href(ws)).catch(() => {});
  }
  function closeOnOutside(event) {
    if (!pickerOpen) return;
    const picker = document.getElementById(PICKER_ID);
    if (picker && !picker.contains(event.target)) pickerOpen = false;
  }
  const openScoped = $derived(
    store.scope !== "all" && links.openWorkspace
      ? links.openWorkspace(store.scope)
      : null,
  );

  const wsCount = (key) => store.countFor("inbox", key);
  const wsState = (key) => workspaceStateLabel(store.perWorkspace[key]);
</script>

<svelte:window
  onclick={closeOnOutside}
  onkeydown={(event) => {
    if (event.key === "Escape" && pickerOpen) pickerOpen = false;
  }}
/>

<AppRail
  mode="live"
  sharedInbox={links.sharedInbox}
  label="Mailboxes and workspaces"
  {nav}
  identity={me}
  accountLabel="Account and settings"
  onCompose={canCompose
    ? () => {
        store.railOpen = false;
        store.modal = "compose";
      }
    : undefined}
  onAccount={(event) =>
    openMenu("rail-more", event.currentTarget, { up: true })}
  data-component="InboxRail"
>
  {#snippet head()}
    {#if links.switcher}
      <WorkspaceSwitcher
        id={PICKER_ID}
        workspaces={links.switcher.workspaces}
        current={links.switcher.current}
        open={pickerOpen}
        onToggle={() => (pickerOpen = !pickerOpen)}
        onPick={pickWorkspace}
        onPreload={preloadWorkspace}
      />
    {:else}
      <div class="rail-brand">
        <Icon name="brand" /><span translate="no">Nexus</span>
      </div>
    {/if}
  {/snippet}
  {#snippet primary()}
    <div class="rail-group">
      {#each MAILBOX_ORDER as mailbox (mailbox)}
        {@const on = store.mailbox === mailbox}
        {@const n = mailbox === "done" ? 0 : store.countFor(mailbox)}
        <button
          class="rail-item"
          class:is-active={on}
          type="button"
          aria-current={on ? "page" : undefined}
          data-mailbox={mailbox}
          onclick={() => pickMailbox(mailbox)}
        >
          <Icon name={MAILBOX_META[mailbox].icon} />
          <span class="rail-item-label">{MAILBOX_META[mailbox].label}</span>
          <span class="rail-count">
            {#if mailbox === "waiting" && live}
              <i class="dot is-live" title="An agent is working"></i>
            {/if}
            {n || ""}
          </span>
        </button>
      {/each}
    </div>
  {/snippet}
  {#snippet navCount(item)}
    {#if item.count === "agents-working" && links.workspace}
      <AgentsNavCount workspace={links.workspace} enabled />
    {/if}
  {/snippet}
  {#snippet extra()}
    {#if showWorkspaces}
      <h2 class="rail-label" id="nx-ws-label">Workspaces</h2>
      <div class="rail-group" role="group" aria-labelledby="nx-ws-label">
        <button
          class="rail-item"
          class:is-active={store.scope === "all"}
          type="button"
          aria-pressed={store.scope === "all"}
          onclick={() => pickScope("all")}
        >
          <i class="ws-dot is-all"></i>
          <span class="rail-item-label">All workspaces</span>
          {#if wsCount("all")}<span class="rail-count">{wsCount("all")}</span
            >{/if}
        </button>
        {#each store.workspaces as ws (ws.key)}
          <button
            class="rail-item"
            class:is-active={store.scope === ws.key}
            type="button"
            aria-pressed={store.scope === ws.key}
            title={wsState(ws.key).label
              ? `${ws.label} · ${wsState(ws.key).title || wsState(ws.key).label}`
              : ws.label}
            onclick={() => pickScope(ws.key)}
          >
            <i class="ws-dot" style="background: var(--ws-{ws.hue})"></i>
            <span class="rail-item-label" translate="no">{ws.label}</span>
            <span class="rail-count">
              {#if wsState(ws.key).label}<span class="rail-ws-state"
                  >{wsState(ws.key).label}</span
                >{/if}
              {wsCount(ws.key) || ""}
            </span>
          </button>
        {/each}
        {#if openScoped}
          <a
            class="rail-item rail-open-ws"
            href={openScoped.href}
            data-open-workspace={store.scope}
          >
            <Icon name="arrowR" />
            <span
              class="rail-item-label"
              translate="no"
              use:tooltip={{
                text: `Open ${openScoped.label}`,
                ifClipped: true,
              }}>Open {openScoped.label}</span
            >
          </a>
        {/if}
      </div>
    {/if}
  {/snippet}
</AppRail>
