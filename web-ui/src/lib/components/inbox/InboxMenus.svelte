<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    agentName,
    presenceOf,
    snoozePresets,
  } from "$lib/inboxThreadModel.js";
  import { copyText } from "$lib/clipboard.js";
  import InboxMenu from "./InboxMenu.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Every popover in the Inbox, rendered once at the shell root so a menu
   * opened from the sliding mobile rail still positions against the viewport.
   * `ui.menu` = { kind, anchor, data }.
   */
  const { store, actions, ui, closeMenu, links, theme } = inboxContext();

  const menu = $derived(ui.menu);
  const data = $derived(menu?.data ?? {});
  const row = $derived(data.key ? store.rowByKey(data.key) : store.selectedRow);
  const agents = $derived(row ? store.agentsFor(row.workspaceKey) : []);
  const recipient = $derived(row ? store.recipientFor(row.key) : null);
  const FILTERS = [
    { id: "unread", label: "Unread", sub: "" },
    { id: "proposal", label: "Needs a decision", sub: "Has an open proposal" },
    { id: "blocked", label: "Blocked", sub: "The agent’s bridge is offline" },
  ];

  function act(fn) {
    closeMenu(false);
    fn();
  }

  function setTo(id) {
    if (!row) return;
    const next = { ...store.toOverride };
    if (id === row.owner_agent?.id) delete next[row.key];
    else next[row.key] = id;
    store.toOverride = next;
    closeMenu(true);
  }

  async function copyLink() {
    closeMenu(false);
    const href = links.thread?.(row) ?? globalThis.location?.href ?? "";
    try {
      await copyText(new URL(href, globalThis.location?.href).toString());
      store.showToast("Link copied");
    } catch {
      store.showToast("The link could not be copied");
    }
  }
</script>

{#if menu}
  <InboxMenu
    anchor={menu.anchor}
    onClose={closeMenu}
    align={data.align ?? "left"}
    up={Boolean(data.up)}
    keepFocus={Boolean(data.keepFocus)}
  >
    {#if menu.kind === "snooze"}
      <div class="menu-label">Snooze until</div>
      {#each snoozePresets(store.now()) as p (p.id)}
        <button
          class="menu-item"
          type="button"
          role="menuitem"
          onclick={() => act(() => void actions.snooze(p.until, data.key))}
        >
          <Icon name={p.icon} /><span class="menu-item-text"
            >{p.label}<span class="menu-item-sub">{p.sub}</span></span
          >
        </button>
      {/each}
    {:else if menu.kind === "thread-more" && row}
      <button
        class="menu-item"
        type="button"
        role="menuitem"
        onclick={() => act(() => (store.modal = "fork"))}
      >
        <Icon name="split" /><span class="menu-item-text"
          >Split off thread<span class="menu-item-sub"
            >Start a focused thread from this one</span
          ></span
        >
      </button>
      {#if store.detail?.context}
        <button
          class="menu-item"
          type="button"
          role="menuitem"
          onclick={() => act(() => (store.drawer = true))}
        >
          <Icon name="layers" /><span class="menu-item-text"
            >Open initiative<span class="menu-item-sub"
              >{store.detail.context.title}</span
            ></span
          >
        </button>
      {/if}
      <button
        class="menu-item"
        type="button"
        role="menuitem"
        onclick={() => act(() => void actions.markRead(row.key, true))}
      >
        <Icon name="inbox" /><span class="menu-item-text">Mark as unread</span>
      </button>
      <button
        class="menu-item"
        type="button"
        role="menuitem"
        onclick={copyLink}
      >
        <Icon name="link" /><span class="menu-item-text">Copy link</span>
      </button>
    {:else if menu.kind === "to" && row}
      <div class="menu-label">Send to</div>
      {#each agents as a (a.id)}
        {@const on = a.id === recipient?.id}
        <button
          class="menu-item"
          type="button"
          role="menuitemradio"
          aria-checked={on}
          onclick={() => setTo(a.id)}
        >
          <span class="menu-item-text">
            <span class="menu-agent"
              ><i class="dot {presenceOf(a).dot}"></i><span translate="no"
                >{agentName(a)}</span
              >{#if a.host}<span class="host">on {a.host}</span>{/if}</span
            >
            <span class="menu-item-sub">{presenceOf(a).label}</span>
          </span>
          {#if on}<Icon name="check" class="is-check" />{/if}
        </button>
      {/each}
      {#if recipient && row.owner_agent?.id && recipient.id !== row.owner_agent.id}
        <div class="menu-sep"></div>
        <button
          class="menu-item"
          type="button"
          role="menuitem"
          onclick={() => act(() => void actions.reroute(recipient.id, row.key))}
        >
          <Icon name="handoff" /><span class="menu-item-text"
            >Make {agentName(recipient)} the owner<span class="menu-item-sub"
              >Future replies go there too</span
            ></span
          >
        </button>
      {/if}
    {:else if menu.kind === "mention"}
      <div class="menu-label">Loop someone in</div>
      {#each data.ids ?? [] as id, i (id)}
        {@const a = agents.find((x) => x.id === id)}
        <button
          class="menu-item"
          class:is-active={i === data.idx}
          type="button"
          role="menuitem"
          tabindex="-1"
          onmousedown={(event) => event.preventDefault()}
          onclick={() => data.onPick?.(id)}
        >
          <Icon name="at" />
          <span class="menu-item-text"
            ><span class="menu-agent"
              ><span translate="no">{agentName(a)}</span>{#if a?.host}<span
                  class="host">on {a.host}</span
                >{/if}</span
            ></span
          >
          <i class="dot {presenceOf(a).dot}"></i>
        </button>
      {/each}
    {:else if menu.kind === "filter"}
      <div class="menu-label">Show only</div>
      {#each FILTERS as f (f.id)}
        <button
          class="menu-item"
          type="button"
          role="menuitemcheckbox"
          aria-checked={store.filters[f.id]}
          onclick={() => {
            store.toggleFilter(f.id);
            void store.refresh({ quiet: true });
          }}
        >
          <span class="menu-item-text"
            >{f.label}{#if f.sub}<span class="menu-item-sub">{f.sub}</span
              >{/if}</span
          >
          {#if store.filters[f.id]}<Icon name="check" class="is-check" />{/if}
        </button>
      {/each}
      {#if Object.values(store.filters).some(Boolean)}
        <div class="menu-sep"></div>
        <button
          class="menu-item"
          type="button"
          role="menuitem"
          onclick={() =>
            act(() => {
              store.filters = {
                unread: false,
                proposal: false,
                blocked: false,
              };
              void store.refresh({ quiet: true });
            })}
        >
          <Icon name="x" /><span class="menu-item-text">Clear filters</span>
        </button>
      {/if}
    {:else if menu.kind === "rail-more"}
      {#each links.more ?? [] as item (item.href)}
        <a
          class="menu-item"
          role="menuitem"
          href={item.href}
          onclick={() => closeMenu(false)}
        >
          <Icon name={item.icon} /><span class="menu-item-text"
            >{item.label}</span
          >
        </a>
      {/each}
      <div class="menu-sep"></div>
      <button
        class="menu-item"
        type="button"
        role="menuitem"
        onclick={() => act(() => theme.toggle())}
      >
        <Icon name={theme.resolved === "dark" ? "sun" : "moon"} /><span
          class="menu-item-text"
          >{theme.resolved === "dark"
            ? "Light appearance"
            : "Dark appearance"}</span
        >
      </button>
      <button
        class="menu-item"
        type="button"
        role="menuitem"
        onclick={() => act(() => (store.modal = "shortcuts"))}
      >
        <Icon name="keyboard" /><span class="menu-item-text"
          >Keyboard shortcuts</span
        >
      </button>
    {/if}
  </InboxMenu>
{/if}
