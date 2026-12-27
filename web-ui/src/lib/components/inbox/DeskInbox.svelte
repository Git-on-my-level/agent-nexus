<script>
  import "./inbox-base.css";
  import "./inbox-layout.css";
  import "./inbox-reader.css";
  import "./inbox-extras.css";
  import "./inbox-picker.css";
  import "./inbox-decision.css";
  import "./inbox-polish.css";
  import { onMount, untrack } from "svelte";
  import { createAttentionHost, externalLink } from "$lib/attentionHost.js";
  import { MAILBOX_META, MAILBOX_ORDER } from "$lib/inboxThreadModel.js";
  import { setInboxContext } from "./inboxContext.js";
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
  function keydown(e) {
    if (e.key === "Escape") {
      ui.shortcuts = false;
      closeMenu(true);
    } else if (
      e.key === "?" &&
      !e.target.matches?.("input, textarea, select, [contenteditable]")
    ) {
      ui.shortcuts = !ui.shortcuts;
    }
  }
  let now = $state(Date.now());
  let warning = $state("");
  function closeMenu(restore) {
    const anchor = ui.menu?.anchor;
    ui.menu = null;
    if (restore) anchor?.focus();
  }
  let reader = $state(null);
  setInboxContext({
    ...session,
    ownerOnly: true,
    onCorrectAnswer: session.onCorrectAnswer ?? (() => reader?.focusAnswer()),
    ui,
    me: session.me ?? { name: "You", initials: "Y" },
    AgentPicker: DeskRecipients,
    HandoffPicker: DeskRecipients,
    openMenu(kind, anchor, data = {}) {
      ui.menu = { kind, anchor, data };
    },
    closeMenu,
  });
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
    const media = window.matchMedia?.("(max-width: 759px)");
    const sync = () => (ui.mobile = Boolean(media?.matches));
    sync();
    media?.addEventListener("change", sync);
    const timer = setInterval(() => (now = Date.now()), 5000);
    window.addEventListener("online", recover);
    void store.refresh().then(() => {
      if (store.disposed) return;
      if (!ui.mobile && !store.selectedKey && store.liveRows[0])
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
<svelte:window onkeydown={keydown} />
{#if ui.shortcuts}
  <ShortcutsPopover canCompose={false} onClose={() => (ui.shortcuts = false)} />
{/if}

<div
  class="nx"
  class:is-mobile={ui.mobile}
  class:is-reading={ui.mobile && store.reading}
  class:is-rail-open={store.railOpen}
  data-component="DeskInboxShell"
  onlocal-save-error={() =>
    (warning = "Draft not saved. Copy your text before leaving.")}
>
  <nav class="rail" aria-label="Inbox">
    {#each MAILBOX_ORDER as box (box)}
      <button
        type="button"
        class="rail-item"
        aria-current={store.mailbox === box ? "page" : undefined}
        onclick={() => {
          store.railOpen = false;
          void store.setMailbox(box, { autoSelect: !ui.mobile });
        }}
      >
        {MAILBOX_META[box].label}
        {store.countFor(box) || ""}
      </button>
    {/each}
    {#if store.workspaces?.length > 1}
      <div class="rail-group" role="group" aria-label="Workspaces">
        <button
          type="button"
          class="rail-item"
          aria-pressed={store.scope === "all"}
          onclick={() => {
            store.railOpen = false;
            store.setScope?.("all");
          }}
        >
          All workspaces
        </button>
        {#each store.workspaces as ws (ws.key)}
          <button
            type="button"
            class="rail-item"
            aria-pressed={store.scope === ws.key}
            onclick={() => {
              store.railOpen = false;
              store.setScope?.(ws.key);
            }}
          >
            {ws.label || ws.key}
          </button>
        {/each}
      </div>
    {/if}
    {#each host.navItems ?? [] as item (item.href)}
      {@const href =
        externalLink(item.href) ??
        (/^\/(?![/\\])/.test(item.href) ? item.href : null)}
      {#if href}<a class="rail-link" {href}>{item.label}</a>{/if}
    {/each}
    {#if typeof host.signOut === "function"}
      <button
        type="button"
        class="rail-item rail-signout"
        onclick={() => host.signOut()}
      >
        Sign out
      </button>
    {/if}
    {@render host.rail?.()}
  </nav>
  <div class="nx-list-col"><ThreadList {now} canCompose={false} /></div>
  <ThreadReader {now} bind:this={reader} />
  {#if ui.mobile && store.railOpen}<button
      class="scrim nx-rail-scrim is-open"
      aria-label="Close navigation"
      onclick={() => (store.railOpen = false)}
    ></button>{/if}
  <InboxMenus />
  {#if warning || store.toast}
    <div class="toast is-visible" role="status">
      {warning || store.toast.text}
      {#if warning}<button onclick={() => (warning = "")}>Dismiss</button>
      {:else if store.toast.undo}<button onclick={store.toast.undo}>Undo</button
        >{/if}
    </div>
  {/if}
</div>

<style>
  .rail {
    background: var(--bg-rail);
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    overflow: auto;
  }
  .rail-item {
    text-align: left;
    padding: 6px;
  }
  [aria-current] {
    font-weight: bold;
    background: var(--bg-surface);
  }
</style>
