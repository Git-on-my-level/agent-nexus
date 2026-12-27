<script>
  import "./inbox-base.css";
  import "./inbox-layout.css";
  import "./inbox-reader.css";
  import "./inbox-extras.css";
  import "./inbox-picker.css";
  import "./inbox-decision.css";
  import "./inbox-polish.css";
  import { onMount, tick } from "svelte";
  import { goto } from "$app/navigation";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { theme } from "$lib/stores/theme.svelte.js";
  import { inboxShortcut } from "$lib/inboxThreadShortcuts.js";
  import { isDeskWorkspace } from "$lib/inboxSources.js";
  import { openProposal } from "$lib/inboxThreadModel.js";
  import { decisionNote } from "$lib/decisionDraftNote.svelte.js";
  import { decisionOptions } from "$lib/inboxDecisionModel.js";
  import AgentPicker from "./AgentPicker.svelte";
  import LoopFactsCard from "./LoopFactsCard.svelte";
  import HandoffPicker from "./HandoffPicker.svelte";
  import { draftFromTimeline } from "$lib/promoteRuling.js";
  import { durableDraft } from "$lib/actions/durableDraft.js";
  import { localWorkScope, canUseLocalWorkScope } from "$lib/localWorkScope.js";
  import ComposeModal from "./ComposeModal.svelte";
  import ContextDrawer from "./ContextDrawer.svelte";
  import ForkModal from "./ForkModal.svelte";
  import PromoteRulingModal from "./PromoteRulingModal.svelte";
  import InboxMenus from "./InboxMenus.svelte";
  import InboxRail from "./InboxRail.svelte";
  import ShortcutsPopover from "./ShortcutsPopover.svelte";
  import ThreadList from "./ThreadList.svelte";
  import ThreadReader from "./ThreadReader.svelte";
  import { setInboxContext } from "./inboxContext.js";

  /**
   * The threaded Inbox: rail, thread list and reader on desktop; a list with
   * a sliding reader and bottom bar on phones. Shared by `/inbox` (one
   * workspace) and the hosted cross-workspace inbox (every workspace), which differ only in
   * the store's source and the links they pass.
   *
   * @type {{
   *   store: import("$lib/inboxThreadsStore.svelte.js").InboxThreadsStore,
   *   links: Record<string, any>,
   *   me?: { name: string, initials: string },
   * }}
   */
  let { store, links, me = { name: "You", initials: "Y" } } = $props();

  const composable = $derived(
    store.workspaces.filter((ws) => !isDeskWorkspace(store, ws.key, ws)),
  );
  const canCompose = $derived(composable.length > 0);

  const ui = $state({
    mobile: false,
    menu: null,
    decisionVisible: true,
    optionCount: 0,
    /** `{ rowKey, decisionId, draft }` while the ruling form is open. */
    promote: null,
    /** decision id -> true once promoted in this session. */
    promoted: {},
    /** The `?` cheat sheet; non-modal, so triage keys keep working. */
    shortcuts: false,
  });

  function openMenu(kind, anchor, data = {}) {
    if (
      ui.menu &&
      ui.menu.kind === kind &&
      ui.menu.anchor === anchor &&
      kind !== "mention"
    ) {
      closeMenu(false);
      return;
    }
    ui.menu = { kind, anchor, data };
  }

  function closeMenu(restore = false) {
    const anchor = ui.menu?.anchor;
    ui.menu = null;
    if (restore && anchor && document.contains(anchor)) anchor.focus?.();
  }

  setInboxContext({
    AgentPicker,
    LoopFactsCard,
    HandoffPicker,
    draftFromTimeline,
    durableDraft: (node, target) =>
      durableDraft(node, target, {
        scopeStore: localWorkScope,
        usable: canUseLocalWorkScope,
      }),
    get store() {
      return store;
    },
    get actions() {
      return store.actions;
    },
    get links() {
      return links;
    },
    get me() {
      return me;
    },
    ui,
    theme,
    openMenu,
    closeMenu,
    onCorrectAnswer: () => reader?.focusAnswer(),
  });

  let now = $state(Date.now());
  let searchInput = $state(null);
  let composerInput = $state(null);
  let reader = $state(null);
  let root = $state(null);
  let dockH = $state(0);

  // Toasts sit above the reply dock, never over Send or its shortcut hint:
  // the dock's live height is published as `--dock-h` on the root.
  $effect(() => {
    if (!root || typeof ResizeObserver !== "function") return;
    let dock = null;
    const sizer = new ResizeObserver(() => {
      dockH = dock?.isConnected ? dock.offsetHeight : 0;
    });
    const find = () => {
      const next = root.querySelector(".composer-dock");
      if (next === dock) return;
      if (dock) sizer.unobserve(dock);
      dock = next;
      if (dock) sizer.observe(dock);
      else dockH = 0;
    };
    const watcher = new MutationObserver(find);
    watcher.observe(root, { childList: true, subtree: true });
    find();
    return () => {
      watcher.disconnect();
      sizer.disconnect();
    };
  });
  // On phones the dock is on screen only while a thread is open.
  const dockShown = $derived(
    dockH > 0 && (!ui.mobile || (store.reading && Boolean(store.selectedRow))),
  );

  $effect(() => {
    if (!canCompose && store.modal === "compose") store.modal = "";
  });
  const overlayOpen = $derived(Boolean(store.modal || ui.menu || store.drawer));
  // Elapsed timers are client arithmetic from started_at: tick every second
  // while the open thread runs, every 5s while a visible row runs, else 30s.
  const isRunning = (row) =>
    row?.mailbox === "waiting" &&
    (row.delivery?.state === "running" ||
      (!row.delivery?.state && Boolean(row.owner_agent?.active_run)));
  const tickMs = $derived(
    isRunning(store.selectedRow)
      ? 1_000
      : store.counts.waiting_active > 0 || store.visibleRows.some(isRunning)
        ? 5_000
        : 30_000,
  );

  $effect(() => {
    const id = setInterval(() => (now = Date.now()), tickMs);
    return () => clearInterval(id);
  });

  $effect(() => {
    if (!store.toast) return;
    const id = store.toast.id;
    const timer = setTimeout(
      () => {
        if (store.toast?.id === id) store.toast = null;
      },
      store.toast.undo ? 5200 : 3200,
    );
    return () => clearTimeout(timer);
  });

  onMount(() => {
    const query = globalThis.matchMedia?.("(max-width: 759px)");
    const sync = () => (ui.mobile = Boolean(query?.matches));
    sync();
    query?.addEventListener?.("change", sync);
    void store.refresh().then(() => {
      if (!ui.mobile && !store.selectedKey && store.liveRows[0])
        store.select(store.liveRows[0].key, { push: false });
    });
    void store.actions.recover().then(() => store.refresh({ quiet: true }));
    return () => {
      query?.removeEventListener?.("change", sync);
      store.actions.flush();
    };
  });

  function onKeydown(event) {
    if (event.defaultPrevented) return;
    const proposal = openProposal(store.detail?.entries);
    const shortcut = inboxShortcut(event, {
      overlayOpen,
      hasThread: Boolean(store.selectedRow),
      optionCount:
        proposal && store.picks[proposal.id] === undefined
          ? decisionOptions(proposal).length
          : 0,
      decisionVisible: ui.decisionVisible,
      inComposer: event.target === composerInput,
    });
    if (!shortcut) return;
    const row = store.selectedRow;
    switch (shortcut.action) {
      case "escape":
        if (ui.menu) return closeMenu(true);
        if (ui.shortcuts) return void (ui.shortcuts = false);
        if (store.modal) return;
        if (store.drawer) return void (store.drawer = false);
        if (store.railOpen) return void (store.railOpen = false);
        if (["INPUT", "TEXTAREA"].includes(event.target?.tagName))
          return event.target.blur();
        if (ui.mobile && store.reading) store.reading = false;
        return;
      case "submit-modal":
        event.preventDefault();
        document.querySelector(".nx [data-modal-submit]")?.click();
        return;
      case "send":
        return;
      case "shortcuts":
        event.preventDefault();
        ui.shortcuts = !ui.shortcuts;
        return;
      case "search":
        event.preventDefault();
        searchInput?.focus();
        return;
      case "compose":
        if (!canCompose) return;
        event.preventDefault();
        store.modal = "compose";
        return;
      case "watch":
        void goto(links.watch);
        return;
      case "move": {
        event.preventDefault();
        // Focus follows the selection when it was already in the list, so
        // the ring never stays on a row that is no longer the open one.
        const inList = Boolean(
          document.activeElement?.closest?.(".nx .thread-list-rows"),
        );
        const key = store.move(shortcut.index);
        void tick().then(() => {
          const el = document.querySelector(
            `.nx [data-thread-key="${CSS.escape(key)}"]`,
          );
          el?.scrollIntoView({ block: "nearest" });
          if (inList)
            el?.querySelector(".thread-row-main")?.focus({
              preventScroll: true,
            });
        });
        return;
      }
      case "resolve":
        if (row.mailbox !== "done") void store.actions.resolve(row.key);
        return;
      case "snooze": {
        const btn = document.querySelector(
          ".nx .thread-header [data-action='snooze']",
        );
        if (btn) openMenu("snooze", btn, { key: row.key, align: "right" });
        return;
      }
      case "reply":
        event.preventDefault();
        composerInput?.focus();
        return;
      case "jump-decision":
        event.preventDefault();
        reader?.jumpToDecision();
        return;
      case "pick": {
        event.preventDefault();
        const options = decisionOptions(proposal);
        // Same note as a click: the draft unless the reader detached it.
        void store.actions.pick(
          row.key,
          proposal,
          shortcut.index,
          options[shortcut.index],
          decisionNote(row.key, proposal.id, store.drafts[row.key]),
        );
        return;
      }
    }
  }

  function bottomMailbox(mailbox) {
    void store.setMailbox(mailbox);
  }
</script>

<svelte:window onkeydown={onKeydown} />

<div
  class="nx"
  bind:this={root}
  style:--dock-h={dockShown ? `${dockH}px` : null}
  class:is-mobile={ui.mobile}
  class:is-reading={ui.mobile && store.reading && Boolean(store.selectedRow)}
  class:is-rail-open={ui.mobile && store.railOpen}
  class:is-drawer-open={!ui.mobile &&
    store.drawer &&
    Boolean(store.detail?.context)}
  data-inbox-takeover
  data-component="InboxShell"
>
  <InboxRail {canCompose} />
  <div class="nx-list-col">
    <ThreadList {now} {canCompose} bind:searchInput />
    <nav class="bottom-bar" aria-label="Inbox navigation">
      {#each [["inbox", "Inbox", "inbox"], ["waiting", "Waiting", "clock"]] as [box, label, icon] (box)}
        <button
          class="bottom-bar-item"
          class:is-active={store.mailbox === box}
          type="button"
          onclick={() => bottomMailbox(box)}
        >
          <Icon name={icon} /><span>{label}</span>
          {#if store.countFor(box)}<span class="count"
              >{store.countFor(box)}</span
            >{/if}
        </button>
      {/each}
      <a class="bottom-bar-item" href={links.watch}
        ><Icon name="eye" /><span>Watch</span></a
      >
      {#if canCompose}
        <button
          class="bottom-bar-item"
          type="button"
          onclick={() => (store.modal = "compose")}
        >
          <Icon name="compose" /><span>New</span>
        </button>
      {/if}
    </nav>
  </div>
  <ThreadReader {now} bind:this={reader} bind:composerInput />

  <div
    class="scrim nx-rail-scrim"
    class:is-open={ui.mobile && store.railOpen}
    aria-hidden="true"
    onclick={() => (store.railOpen = false)}
  ></div>
  <ContextDrawer open={store.drawer && Boolean(store.detail?.context)} />

  {#if store.modal === "compose" && canCompose}
    <ComposeModal workspaces={composable} onClose={() => (store.modal = "")} />
  {:else if store.modal === "fork"}
    <ForkModal onClose={() => (store.modal = "")} />
  {:else if store.modal === "promote" && ui.promote}
    <PromoteRulingModal
      rowKey={ui.promote.rowKey}
      draft={ui.promote.draft}
      requester={ui.promote.requester ?? ""}
      requesterId={ui.promote.requesterId ?? ""}
      onClose={() => {
        store.modal = "";
        ui.promote = null;
      }}
      onSaved={() => {
        const id = ui.promote?.decisionId;
        if (id) ui.promoted = { ...ui.promoted, [id]: true };
      }}
    />
  {/if}

  <InboxMenus />

  {#if ui.shortcuts}
    <ShortcutsPopover {canCompose} onClose={() => (ui.shortcuts = false)} />
  {/if}

  <div
    class="toast"
    class:is-visible={Boolean(store.toast)}
    role="status"
    aria-live="polite"
  >
    {#if store.toast}
      <span>{store.toast.text}</span>
      {#if store.toast.undo}
        <button
          class="text-btn"
          type="button"
          onclick={() => {
            const inverse = store.toast?.undo;
            store.toast = null;
            void inverse?.();
          }}>Undo</button
        >
      {/if}
    {/if}
  </div>
</div>
