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
  import ComposeModal from "./ComposeModal.svelte";
  import ForkModal from "./ForkModal.svelte";

  let { host } = $props();
  const session = untrack(() => createAttentionHost(host));
  const { store } = session;
  const ui = $state({ mobile: false, menu: null, decisionVisible: true });
  let now = $state(Date.now());
  let warning = $state("");
  function closeMenu(restore) {
    const anchor = ui.menu?.anchor;
    ui.menu = null;
    if (restore) anchor?.focus();
  }
  setInboxContext({
    ...session,
    ui,
    me: { name: "You", initials: "Y" },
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
      store.dispose();
    };
  });
</script>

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
    <button
      class="btn"
      type="button"
      onclick={() => {
        store.railOpen = false;
        store.modal = "compose";
      }}>New thread</button
    >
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
    {#each host.navItems ?? [] as item (item.href)}
      {@const href =
        externalLink(item.href) ??
        (/^\/(?![/\\])/.test(item.href) ? item.href : null)}
      {#if href}<a {href}>{item.label}</a>{/if}
    {/each}
    {@render host.rail?.()}
    {#each Object.entries(store.pending) as [key, items] (key)}
      {#each items.filter((item) => item.action === "compose" && item.state === "failed") as item (item.id)}
        <div role="alert">
          {item.subject} · {item.error}
          <button
            type="button"
            onclick={() =>
              store.actions.retryPending(key, item.id, { asNew: item.expired })}
            >{item.expired ? "Retry as new (may duplicate)" : "Retry"}</button
          >
        </div>
      {/each}
    {/each}
  </nav>
  <div class="nx-list-col"><ThreadList {now} /></div>
  <ThreadReader {now} />
  {#if ui.mobile && store.railOpen}<button
      class="scrim nx-rail-scrim is-open"
      aria-label="Close navigation"
      onclick={() => (store.railOpen = false)}
    ></button>{/if}
  <InboxMenus />
  {#if store.modal === "compose"}<ComposeModal
      onClose={() => (store.modal = "")}
    />
  {:else if store.modal === "fork"}<ForkModal
      onClose={() => (store.modal = "")}
    />{/if}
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
