<script>
  import { fromAction } from "svelte/attachments";
  import "./deskRail.css";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import { MAILBOX_META, MAILBOX_ORDER } from "$lib/inboxThreadModel.js";
  import { theme } from "$lib/stores/theme.svelte.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * The Inbox's rail: mailboxes, the host's main destinations, workspaces
   * to scope the list by, and the account row. Secondary links, shortcuts
   * and sign-out live in the account menu (`rail-more` in InboxMenus).
   *
   * @type {{
   *   primaryNav: Array<{ href: string, label: string, icon?: string }>,
   *   extra?: import("svelte").Snippet,
   * }}
   */
  let { primaryNav, extra } = $props();

  const context = inboxContext();
  const { store, openMenu, ui } = context;
  const me = $derived(context.me);
  const themeLabel = $derived(
    theme.resolved === "dark" ? "Light appearance" : "Dark appearance",
  );

  function pickMailbox(mailbox) {
    store.railOpen = false;
    void store.setMailbox(mailbox, { autoSelect: !ui.mobile });
  }

  function pickScope(key) {
    store.railOpen = false;
    void store.setScope(key, { autoSelect: !ui.mobile });
  }
</script>

<nav class="app-rail rail" aria-label="Inbox" data-component="DeskRail">
  <div class="rail-brand">
    <Icon name="brand" /><span translate="no">Nexus</span>
  </div>
  <div class="rail-scroll">
    <div class="rail-group">
      {#each MAILBOX_ORDER as box (box)}
        <button
          class={["rail-item", { "is-active": store.mailbox === box }]}
          type="button"
          aria-current={store.mailbox === box ? "page" : undefined}
          data-mailbox={box}
          onclick={() => pickMailbox(box)}
        >
          <Icon name={MAILBOX_META[box].icon} />
          <span class="rail-item-label">{MAILBOX_META[box].label}</span>
          <span class="rail-count">
            {#if box === "waiting" && store.counts.waiting_active > 0}
              <i class="dot is-live" title="An agent is working"></i>
            {/if}
            {box === "done" ? "" : store.countFor(box) || ""}
          </span>
        </button>
      {/each}
    </div>
    {#if primaryNav.length}
      <div class="rail-group">
        {#each primaryNav as item (item.href)}
          <a class="rail-item" href={item.href}>
            <Icon name={item.icon || "audit"} />
            <span class="rail-item-label">{item.label}</span>
          </a>
        {/each}
      </div>
    {/if}
    {#if store.workspaces.length > 1}
      <h2 class="rail-label" id="nx-ws-label">Workspaces</h2>
      <div class="rail-group" role="group" aria-labelledby="nx-ws-label">
        <button
          class={["rail-item", { "is-active": store.scope === "all" }]}
          type="button"
          aria-pressed={store.scope === "all"}
          onclick={() => pickScope("all")}
        >
          <i class="ws-dot is-all"></i>
          <span class="rail-item-label">All workspaces</span>
          <span class="rail-count">{store.countFor("inbox", "all") || ""}</span>
        </button>
        {#each store.workspaces as ws, i (ws.key)}
          <button
            class={["rail-item", { "is-active": store.scope === ws.key }]}
            type="button"
            aria-pressed={store.scope === ws.key}
            onclick={() => pickScope(ws.key)}
          >
            <i
              class="ws-dot"
              style="background: var(--ws-{ws.hue || (i % 8) + 1})"
            ></i>
            <span
              class="rail-item-label"
              translate="no"
              {@attach fromAction(tooltip, () => ({
                text: ws.label || ws.key,
                ifClipped: true,
              }))}>{ws.label || ws.key}</span
            >
            <span class="rail-count"
              >{store.countFor("inbox", ws.key) || ""}</span
            >
          </button>
        {/each}
      </div>
    {/if}
    {@render extra?.()}
  </div>
  <div class="rail-foot">
    <button
      class="rail-item"
      type="button"
      aria-label="Account menu: {me.name}"
      aria-haspopup="menu"
      aria-expanded="false"
      onclick={(event) =>
        openMenu("rail-more", event.currentTarget, { up: true })}
    >
      <span class="avatar is-me" aria-hidden="true">{me.initials}</span>
      <span class="rail-item-label" translate="no">{me.name}</span>
      <Icon name="more" />
    </button>
    <button
      class="icon-btn"
      type="button"
      aria-label={themeLabel}
      {@attach fromAction(tooltip, () => themeLabel)}
      onclick={() => theme.toggle()}
    >
      <Icon name={theme.resolved === "dark" ? "sun" : "moon"} />
    </button>
  </div>
</nav>
