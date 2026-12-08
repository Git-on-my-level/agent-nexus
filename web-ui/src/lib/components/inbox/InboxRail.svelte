<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { MAILBOX_META, MAILBOX_ORDER } from "$lib/inboxThreadModel.js";
  import { inboxContext } from "./inboxContext.js";

  const { store, openMenu, links, me, theme, ui } = inboxContext();

  const live = $derived(store.counts.waiting_active > 0);
  const dark = $derived(theme.resolved === "dark");
  const showWorkspaces = $derived(store.workspaces.length > 1);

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

<aside
  class="rail"
  data-component="InboxRail"
  aria-label="Mailboxes and workspaces"
>
  <div class="rail-brand">
    <Icon name="brand" /><span translate="no">Nexus</span>
  </div>
  <button
    class="rail-compose"
    type="button"
    title="New thread"
    onclick={() => {
      store.railOpen = false;
      store.modal = "compose";
    }}
  >
    <Icon name="compose" /><span>New thread</span>
  </button>

  <nav class="rail-scroll" aria-label="Mailboxes">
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

    <div class="rail-group">
      <a
        class="rail-item"
        href={links.watch}
        data-sveltekit-preload-data="hover"
      >
        <Icon name="eye" /><span class="rail-item-label">Watch</span>
      </a>
    </div>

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
  </nav>

  <div class="rail-foot">
    <button
      class="rail-item"
      type="button"
      aria-haspopup="menu"
      aria-expanded="false"
      onclick={(event) =>
        openMenu("rail-more", event.currentTarget, { up: true })}
    >
      <span class="avatar is-me" aria-hidden="true">{me.initials}</span>
      <span class="rail-item-label">More</span>
      <span class="rail-count"><Icon name="chevU" /></span>
    </button>
    <button
      class="icon-btn"
      type="button"
      aria-label="Switch to {dark ? 'light' : 'dark'} appearance"
      title="Switch to {dark ? 'light' : 'dark'} appearance"
      onclick={() => theme.toggle()}
    >
      <Icon name={dark ? "sun" : "moon"} />
    </button>
  </div>
</aside>
