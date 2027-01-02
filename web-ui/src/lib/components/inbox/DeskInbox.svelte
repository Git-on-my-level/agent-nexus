<script>
  import "./inbox-base.css";
  import "./inbox-layout.css";
  import "./inbox-reader.css";
  import "./inbox-extras.css";
  import "./inbox-picker.css";
  import "./inbox-decision.css";
  import "./inbox-polish.css";
  import "./inbox-follow-up.css";
  import "./inbox-mobile.css";
  import { onMount, tick, untrack } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { createAttentionHost, navLinks } from "$lib/attentionHost.js";
  import { decisionNote } from "$lib/decisionDraftNote.svelte.js";
  import { decisionOptions } from "$lib/inboxDecisionModel.js";
  import { MAILBOX_META, openProposal, rowKey } from "$lib/inboxThreadModel.js";
  import { inboxShortcut } from "$lib/inboxThreadShortcuts.js";
  import { theme } from "$lib/stores/theme.svelte.js";
  import { setInboxContext } from "./inboxContext.js";
  import DeskRail from "./DeskRail.svelte";
  import ThreadList from "./ThreadList.svelte";
  import ThreadReader from "./ThreadReader.svelte";
  import DeskRecipients from "./DeskRecipients.svelte";
  import InboxMenus from "./InboxMenus.svelte";
  import ShortcutsPopover from "./ShortcutsPopover.svelte";
  let { host = {}, session: supplied } = $props();
  const session = untrack(() => supplied ?? createAttentionHost(host));
  const { store } = session;
  const ui = $state({
    mobile: false,
    menu: null,
    decisionVisible: true,
    shortcuts: false,
  });
  let now = $state(Date.now());
  let warning = $state("");
  function closeMenu(restore) {
    const anchor = ui.menu?.anchor;
    ui.menu = null;
    if (restore) anchor?.focus();
  }
  let reader = $state(null);
  let searchInput = $state(null);
  let composerInput = $state(null);
  let root = $state(null);
  let dockH = $state(0);
  const primaryNav = $derived(navLinks(host.primaryNav));
  setInboxContext({
    ...session,
    ownerOnly: true,
    onCorrectAnswer: session.onCorrectAnswer ?? (() => reader?.focusAnswer()),
    ui,
    get me() {
      return host.me ?? { name: "You", initials: "Y" };
    },
    get moreLinks() {
      return navLinks(host.navItems);
    },
    get signOut() {
      return typeof host.signOut === "function" ? () => host.signOut() : null;
    },
    AgentPicker: DeskRecipients,
    HandoffPicker: DeskRecipients,
    focusReply: () => composerInput?.focus(),
    openMenu,
    closeMenu,
  });

  function openMenu(kind, anchor, data = {}) {
    if (ui.menu?.kind === kind && ui.menu.anchor === anchor) closeMenu(false);
    else ui.menu = { kind, anchor, data };
  }

  function onKeydown(event) {
    if (event.defaultPrevented) return;
    const row = store.selectedRow;
    const proposal = openProposal(store.detail?.entries);
    const options =
      proposal && store.picks[proposal.id] === undefined
        ? decisionOptions(proposal)
        : [];
    const shortcut = inboxShortcut(event, {
      overlayOpen: Boolean(ui.menu),
      hasThread: Boolean(row),
      optionCount: options.length,
      decisionVisible: ui.decisionVisible,
    });
    if (!shortcut) return;
    if (shortcut.action === "escape") return escape(event.target);
    event.preventDefault();
    switch (shortcut.action) {
      case "shortcuts":
        ui.shortcuts = !ui.shortcuts;
        return;
      case "search":
        searchInput?.focus();
        return;
      case "move":
        move(shortcut.index);
        return;
      case "resolve":
        if (row.mailbox !== "done") void store.actions.resolve(row.key);
        return;
      case "snooze": {
        const button = root.querySelector(
          ".thread-header [data-action='snooze']",
        );
        if (button)
          openMenu("snooze", button, { key: row.key, align: "right" });
        return;
      }
      case "reply":
        composerInput?.focus();
        return;
      case "jump-decision":
        reader?.jumpToDecision();
        return;
      case "pick":
        // Same note as a click: the draft unless the reader detached it.
        void store.actions.pick(
          row.key,
          proposal,
          shortcut.index,
          options[shortcut.index],
          decisionNote(row.key, proposal.id, store.drafts[row.key]),
        );
    }
  }

  function escape(target) {
    if (ui.menu) closeMenu(true);
    else if (ui.shortcuts) ui.shortcuts = false;
    else if (store.railOpen) store.railOpen = false;
    else if (["INPUT", "TEXTAREA"].includes(target?.tagName)) target.blur();
    else if (ui.mobile) store.reading = false;
  }

  function move(delta) {
    // Focus follows the selection when it was already in the list, so the
    // ring never stays on a row that is no longer the open one.
    const inList = Boolean(
      document.activeElement?.closest?.(".nx .thread-list-rows"),
    );
    const key = store.move(delta);
    void tick().then(() => {
      const el = [...(root?.querySelectorAll("[data-thread-key]") ?? [])].find(
        (node) => node.dataset.threadKey === key,
      );
      el?.scrollIntoView({ block: "nearest" });
      if (inList)
        el?.querySelector(".thread-row-main")?.focus({ preventScroll: true });
    });
  }

  // Toasts sit above the reply dock, never over Send: the dock's live height
  // is published as `--dock-h` on the root.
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
  const dockShown = $derived(dockH > 0 && (!ui.mobile || store.reading));

  let wake;
  async function recover() {
    try {
      const due = await session.recover();
      if (store.disposed) return;
      clearTimeout(wake);
      if (Number.isFinite(due))
        wake = setTimeout(recover, Math.max(0, due - Date.now()));
      if (!store.disposed) await store.refresh({ quiet: true });
    } catch {
      warning = "Could not restore pending sends. Reload to retry.";
    }
  }
  $effect(() => {
    if (!store.toast) return;
    const timer = setTimeout(() => (store.toast = null), 5200);
    return () => clearTimeout(timer);
  });
  onMount(() => {
    theme.start();
    const media = window.matchMedia?.("(max-width: 759px)");
    const sync = () => (ui.mobile = Boolean(media?.matches));
    sync();
    media?.addEventListener("change", sync);
    const timer = setInterval(() => (now = Date.now()), 5000);
    window.addEventListener("online", recover);
    void store.refresh().then(() => {
      if (store.disposed) return;
      if (host.initialThreadId && !store.selectedKey) {
        store.select(rowKey("desk", host.initialThreadId), { push: false });
      } else if (!ui.mobile && !store.selectedKey && store.liveRows[0])
        store.select(store.liveRows[0].key);
      void recover();
    });
    return () => {
      clearInterval(timer);
      clearTimeout(wake);
      media?.removeEventListener("change", sync);
      window.removeEventListener("online", recover);
      store.actions.flush();
      if (!supplied) store.dispose();
    };
  });
</script>
<svelte:window onkeydown={onKeydown} />

<div
  class={[
    "nx",
    {
      "is-mobile": ui.mobile,
      "is-reading": ui.mobile && store.reading,
      "is-rail-open": store.railOpen,
    },
  ]}
  bind:this={root}
  style:--dock-h={dockShown ? `${dockH}px` : null}
  data-component="DeskInboxShell"
  onlocal-save-error={() =>
    (warning = "Draft not saved. Copy your text before leaving.")}
>
  <DeskRail {primaryNav} extra={host.rail} />
  <div class="nx-list-col">
    <ThreadList {now} canCompose={false} bind:searchInput />
    <nav class="bottom-bar" aria-label="Inbox navigation">
      {#each ["inbox", "waiting", "fyi"] as box (box)}
        <button
          class={["bottom-bar-item", { "is-active": store.mailbox === box }]}
          type="button"
          aria-current={store.mailbox === box ? "page" : undefined}
          onclick={() => void store.setMailbox(box)}
        >
          <Icon name={MAILBOX_META[box].icon} />
          <span>{MAILBOX_META[box].label}</span>
          {#if store.countFor(box)}<span class="count"
              >{store.countFor(box)}</span
            >{/if}
        </button>
      {/each}
      {#if primaryNav.length}
        <a class="bottom-bar-item" href={primaryNav[0].href}>
          <Icon name={primaryNav[0].icon || "audit"} />
          <span>{primaryNav[0].label}</span>
        </a>
      {/if}
    </nav>
  </div>
  <ThreadReader {now} bind:this={reader} bind:composerInput />
  {#if ui.mobile && store.railOpen}<button
      class="scrim nx-rail-scrim is-open"
      aria-label="Close navigation"
      onclick={() => (store.railOpen = false)}
    ></button>{/if}
  <InboxMenus />
  {#if ui.shortcuts}
    <ShortcutsPopover onClose={() => (ui.shortcuts = false)} />
  {/if}
  {#if warning || store.toast}
    <div class="toast is-visible" role="status">
      <span>{warning || store.toast.text}</span>
      {#if warning}
        <button class="text-btn" type="button" onclick={() => (warning = "")}
          >Dismiss</button
        >
      {:else if store.toast.undo}
        <button
          class="text-btn"
          type="button"
          onclick={() => {
            const { undo } = store.toast;
            store.toast = null;
            void undo();
          }}>Undo</button
        >
      {/if}
    </div>
  {/if}
</div>
