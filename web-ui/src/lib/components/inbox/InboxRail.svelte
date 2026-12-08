<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import AppRail from "$lib/components/layout/AppRail.svelte";
  import AgentsNavCount from "$lib/components/agents/AgentsNavCount.svelte";
  import { MAILBOX_META, MAILBOX_ORDER } from "$lib/inboxThreadModel.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * The Inbox's rail: the shared AppRail in live mode. Mailboxes are live
   * store buttons; Watch and the other destinations are links, so the
   * chrome is the same one every other page shows.
   */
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

  const wsCount = (key) =>
    key === "all" ? store.counts.inbox : store.countFor("inbox", key);
  const asleep = (key) => store.perWorkspace[key]?.source === "cached";
</script>

<AppRail
  mode="live"
  label="Mailboxes and workspaces"
  {nav}
  identity={me}
  accountLabel="Account and settings"
  onCompose={() => {
    store.railOpen = false;
    store.modal = "compose";
  }}
  onAccount={(event) =>
    openMenu("rail-more", event.currentTarget, { up: true })}
  data-component="InboxRail"
>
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
            title={asleep(ws.key)
              ? `${ws.label} is asleep; showing last known threads`
              : ws.label}
            onclick={() => pickScope(ws.key)}
          >
            <i class="ws-dot" style="background: var(--ws-{ws.hue})"></i>
            <span class="rail-item-label" translate="no">{ws.label}</span>
            <span class="rail-count">
              {#if asleep(ws.key)}<span class="rail-asleep">asleep</span>{/if}
              {wsCount(ws.key) || ""}
            </span>
          </button>
        {/each}
      </div>
    {/if}
  {/snippet}
</AppRail>
