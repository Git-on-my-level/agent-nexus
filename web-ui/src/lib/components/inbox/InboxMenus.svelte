<script>
  import { snoozePresets } from "$lib/inboxThreadModel.js";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { copyText } from "$lib/clipboard.js";
  import InboxMenu from "./InboxMenu.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Every popover in the Inbox, rendered once at the shell root so a menu
   * opened from the sliding mobile rail still positions against the viewport.
   * `ui.menu` = { kind, anchor, data }.
   */
  const {
    store,
    actions,
    ui,
    closeMenu,
    links,
  } = inboxContext();

  const menu = $derived(ui.menu);
  const data = $derived(menu?.data ?? {});
  const row = $derived(data.key ? store.rowByKey(data.key) : store.selectedRow);
  const FILTERS = [
    { id: "unread", label: "Unread", sub: "" },
    { id: "proposal", label: "Needs a decision", sub: "Has an open proposal" },
  ];

  function act(fn) {
    closeMenu(false);
    fn();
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
        onclick={copyLink}
      >
        <Icon name="link" /><span class="menu-item-text">Copy link</span>
      </button>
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
    {/if}
  </InboxMenu>
{/if}
