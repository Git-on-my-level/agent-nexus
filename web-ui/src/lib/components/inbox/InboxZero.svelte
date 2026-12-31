<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { agentLabel, waitState } from "$lib/inboxThreadModel.js";
  import { inboxContext } from "./inboxContext.js";

  /** @type {{ now: number }} */
  let { now } = $props();

  const { store, actions, links } = inboxContext();

  const scope = $derived(
    store.scope === "all" || store.workspaces.length < 2
      ? ""
      : ` in ${store.workspace(store.scope)?.label ?? ""}`,
  );
  const waiting = $derived(
    store.waitingPreview.map((row) => ({ row, state: waitState(row, now) })),
  );
  const snoozed = $derived(store.countFor("snoozed"));

  function open(row) {
    store.resetView();
    void store.setMailbox("waiting").then(() => store.select(row.key));
  }
</script>

<div class="inbox-zero" data-component="InboxZero">
  <div class="inbox-zero-in">
    <svg class="inbox-zero-mark" viewBox="0 0 148 88" aria-hidden="true">
      <path class="mark-horizon is-drawn" pathLength="1" d="M14 62h120" />
      <path
        class="mark-sun is-drawn"
        pathLength="1"
        d="M50 62a24 24 0 0 1 48 0"
      />
      <path
        class="mark-ray is-drawn"
        pathLength="1"
        d="M74 26v-8M48.5 36.5l-5.5-5.5M99.5 36.5l5.5-5.5M38 51h-7M110 51h7"
      />
      <path class="mark-ripple is-drawn" pathLength="1" d="M56 71h36" />
      <path class="mark-ripple is-drawn" pathLength="1" d="M66 79h16" />
    </svg>
    <h2>All caught up{scope}</h2>
    <p class="inbox-zero-sub">
      {waiting.length
        ? "Nothing needs you right now. Here’s what your agents are on:"
        : "Nothing needs you, and no agent is waiting on a reply."}
    </p>
    {#if waiting.length}
      <div class="inbox-zero-list">
        {#each waiting as { row, state } (row.key)}
          <button
            class="inbox-zero-row"
            type="button"
            onclick={() => open(row)}
          >
            <span class="inbox-zero-row-dot"><i class="dot {state.dot}"></i></span>
            <span class="inbox-zero-row-text">
              <span class="inbox-zero-row-subject">{row.subject}</span>
              <span class="inbox-zero-row-meta">
                <span translate="no">{agentLabel(row.owner_agent)}</span><span
                  class="sep">·</span
                ><span class={state.tone ? `tone-${state.tone}` : ""}>{state.row}</span>
              </span>
            </span>
          </button>
        {/each}
      </div>
    {/if}
    {#if store.zeroNote}
      <div class="inbox-zero-note" role="status">
        <Icon name="done" />
        <span>{store.zeroNote.text}</span>
        {#if store.zeroNote.undo}
          <button
            class="text-btn"
            type="button"
            onclick={() => void actions.undo()}
          >
            <Icon name="undo" />Undo
          </button>
        {/if}
      </div>
    {/if}
    <p class="inbox-zero-foot">
      {#if snoozed === 1}One snoozed thread comes back later.{:else if snoozed}{snoozed}
        snoozed threads come back later.{/if}
      {#if links.watch}<a href={links.watch}>Open Watch</a>{/if}
    </p>
  </div>
</div>
