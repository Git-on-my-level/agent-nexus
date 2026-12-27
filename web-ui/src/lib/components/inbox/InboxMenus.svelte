<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import { agentLabel, snoozePresets } from "$lib/inboxThreadModel.js";
  import { isDeskWorkspace } from "$lib/inboxSources.js";
  import { copyText } from "$lib/clipboard.js";
  import InboxMenu from "./InboxMenu.svelte";
  import { subjectCrumb } from "$lib/inboxDecisionModel.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Every popover in the Inbox, rendered once at the shell root so a menu
   * opened from the sliding mobile rail still positions against the viewport.
   * `ui.menu` = { kind, anchor, data }.
   */
  const {
    store,
    actions,
    AgentPicker,
    ui,
    closeMenu,
    links,
    theme,
    me,
    ownerOnly,
  } = inboxContext();

  const menu = $derived(ui.menu);
  const data = $derived(menu?.data ?? {});
  const row = $derived(data.key ? store.rowByKey(data.key) : store.selectedRow);
  const agents = $derived(
    data.workspaceKey
      ? store.agentsFor(data.workspaceKey)
      : row
        ? store.agentsFor(row.workspaceKey)
        : [],
  );
  const PICKERS = new Set(["to", "mention", "compose-to"]);
  const pickerKey = $derived(data.workspaceKey || row?.workspaceKey || "");
  const pickerTotals = $derived(
    pickerKey ? (store.pickerTotalsFor?.(pickerKey) ?? null) : null,
  );
  const searchAgents = (q, opts) =>
    store.searchAgents?.(pickerKey, q, opts) ?? Promise.resolve(null);
  const recipient = $derived(row ? store.recipientFor(row.key) : null);
  const crumb = $derived(
    row ? subjectCrumb(row, store.details[row.key]?.detail ?? null) : null,
  );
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
    keepFocus={Boolean(data.keepFocus) || PICKERS.has(menu.kind)}
    variant={PICKERS.has(menu.kind) ? "picker" : ""}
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
      {#if !ownerOnly && !isDeskWorkspace(store, row.workspaceKey)}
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
      {/if}
      {#if !links.externalOnly && store.detail?.context}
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
      {:else if crumb && links.subject?.(crumb.ref, row.workspaceKey)}
        <a
          class="menu-item"
          role="menuitem"
          href={links.subject(crumb.ref, row.workspaceKey)}
          onclick={() => closeMenu(false)}
        >
          <Icon name="layers" /><span class="menu-item-text"
            >Open initiative<span class="menu-item-sub">{crumb.title}</span
            ></span
          >
        </a>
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
      <AgentPicker
        {agents}
        selectedId={recipient?.id ?? ""}
        ownerId={row.owner_agent?.id ?? ""}
        total={pickerTotals?.total ?? null}
        truncated={pickerTotals?.truncated ?? false}
        search={searchAgents}
        onPick={setTo}
      >
        {#snippet footer()}
          {#if recipient && row.owner_agent?.id && recipient.id !== row.owner_agent.id}
            <div class="picker-actions">
              <button
                class="menu-item"
                type="button"
                role="menuitem"
                onclick={() =>
                  act(() => void actions.reroute(recipient.id, row.key))}
              >
                <Icon name="handoff" /><span class="menu-item-text"
                  >Make {agentLabel(recipient)} the owner<span
                    class="menu-item-sub">Future replies go there too</span
                  ></span
                >
              </button>
            </div>
          {/if}
        {/snippet}
      </AgentPicker>
    {:else if menu.kind === "compose-to"}
      <AgentPicker
        {agents}
        selectedId={data.selectedId ?? ""}
        total={pickerTotals?.total ?? null}
        truncated={pickerTotals?.truncated ?? false}
        search={searchAgents}
        onPick={(id) => {
          data.onPick?.(id);
          closeMenu(true);
        }}
      />
    {:else if menu.kind === "mention"}
      <AgentPicker
        {agents}
        mode="mention"
        ids={data.ids ?? []}
        activeIndex={data.idx ?? 0}
        onPick={(id) => data.onPick?.(id)}
      />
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
      <div class="menu-account">
        <span class="avatar is-me" aria-hidden="true">{me.initials}</span>
        <span class="menu-item-text"
          ><span
            class="menu-account-name"
            translate="no"
            use:tooltip={{ text: me.name, ifClipped: true }}>{me.name}</span
          >{#if me.secondary}<span class="menu-item-sub">{me.secondary}</span
            >{/if}</span
        >
      </div>
      <div class="menu-sep"></div>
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
        onclick={() => act(() => (ui.shortcuts = true))}
      >
        <Icon name="keyboard" /><span class="menu-item-text"
          >Keyboard shortcuts</span
        >
      </button>
    {/if}
  </InboxMenu>
{/if}
