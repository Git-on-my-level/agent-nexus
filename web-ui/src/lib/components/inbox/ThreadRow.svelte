<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import HostGlyph from "$lib/components/page/HostGlyph.svelte";
  import { ambiguousNames, parseAgentIdentity } from "$lib/agentIdentity.js";
  import { mailboxLabel, relTime, rowMeta } from "$lib/inboxThreadModel.js";
  import { overdueCue } from "$lib/inboxFollowUp.js";
  import { waitReceipt } from "$lib/inboxWaitReceipt.js";
  import { onDestroy, tick } from "svelte";
  import { inboxContext } from "./inboxContext.js";

  const WARM_DELAY_MS = 80;

  /**
   * `ambiguous` is the lower-cased agent names that repeat in each workspace,
   * computed once by the list; standalone rows fall back to their own.
   * @type {{ row: any, now: number, ambiguous?: Map<string, Set<string>> | null }}
   */
  let { row, now, ambiguous = null } = $props();

  const { store, actions, openMenu, ui, focusReply } =
    inboxContext();

  const selected = $derived(row.key === store.selectedKey);
  const ghost = $derived(Boolean(row.ghostOf));
  const meta = $derived(
    ghost
      ? { text: `moved to ${mailboxLabel(row.ghostOf)}`, tone: "", dot: "" }
      : rowMeta(row, now),
  );
  // Waiting rows read as a calm lifecycle receipt with the exact time seen.
  const receipt = $derived(
    !ghost && row.mailbox === "waiting" ? waitReceipt(row, now) : null,
  );
  const overdue = $derived(ghost ? null : overdueCue(row));
  const ws = $derived(store.workspace(row.workspaceKey));
  // The host lives in the reader and the tooltip; the row has no room for it.
  const who = $derived(
    parseAgentIdentity(row.owner_agent ?? row.last_actor ?? {}),
  );
  // A name on two machines gets its machine's glyph; the text stays short.
  const clash = $derived(
    Boolean(who.host) &&
      (
        ambiguous?.get(row.workspaceKey) ??
        ambiguousNames(store.agentsFor(row.workspaceKey))
      ).has(who.name.toLowerCase()),
  );
  const ownerHostDisplay = $derived(
    (row.owner_agent ?? row.last_actor)?.host_display ?? "",
  );
  const showWs = $derived(store.workspaces.length > 1 && store.scope === "all");
  const quick = $derived(
    ghost
      ? []
      : ({
          inbox: overdue
            ? ["nudge", "wait", "resolve"]
            : ["snooze", "resolve"],
          fyi: ["snooze", "resolve"],
          waiting: ["snooze", "resolve"],
          snoozed: ["to-inbox", "resolve"],
          done: ["reopen"],
        }[row.mailbox] ?? []),
  );
  const QUICK = {
    snooze: { icon: "moon", label: "Snooze" },
    nudge: { icon: "reply", label: "Nudge" },
    wait: { icon: "clock", label: "Wait longer" },
    resolve: { icon: "check", label: "Resolve" },
    "to-inbox": { icon: "inboxIn", label: "Move to Inbox" },
    reopen: { icon: "inboxIn", label: "Reopen" },
  };

  // Warm the thread once the pointer or focus rests on its row, so opening
  // it paints at once. A pass-through never starts a request.
  let warmTimer;
  function warm() {
    if (ghost || selected) return;
    clearTimeout(warmTimer);
    warmTimer = setTimeout(() => store.prefetchDetail(row.key), WARM_DELAY_MS);
  }
  function cool() {
    clearTimeout(warmTimer);
    store.cancelPrefetch(row.key);
  }
  onDestroy(() => clearTimeout(warmTimer));

  function quickAction(kind, event) {
    if (kind === "snooze" || kind === "wait")
      openMenu("snooze", event.currentTarget, { key: row.key, align: "right" });
    else if (kind === "nudge") {
      void store.select(row.key);
      void tick().then(() => focusReply?.());
    } else if (kind === "resolve") void actions.resolve(row.key);
    else if (kind === "to-inbox") void actions.snooze(null, row.key);
    else if (kind === "reopen") void actions.reopen(row.key);
  }
</script>

<div
  class={[
    "thread-row",
    {
      "is-selected": selected,
      "is-unread": row.unread && !ghost,
      "is-ghost": ghost,
    },
  ]}
  data-component="ThreadRow"
  data-thread-key={row.key}
  role="listitem"
>
  <button
    class="thread-row-main"
    type="button"
    aria-current={selected ? "true" : undefined}
    onclick={() => store.select(row.key)}
    onpointerenter={(event) => event.pointerType === "mouse" && warm()}
    onpointerleave={cool}
    onfocus={warm}
    onblur={cool}
  >
    <span class="thread-row-gutter">
      {#if meta.dot}<i class="dot {meta.dot}" aria-hidden="true"></i>{/if}
    </span>
    <span class="thread-row-subject">
      {#if row.unread}<span class="sr-only">Unread. </span>{/if}{row.subject}
    </span>
    <time class="thread-row-time" datetime={row.last_activity_at}
      >{relTime(row.last_activity_at, now)}</time
    >
    <span class="thread-row-meta">
      <span class="thread-row-owner" translate="no" title={who.full}
        >{#if clash}<HostGlyph
            host={who.host}
            display={ownerHostDisplay}
            size="xs"
          />{/if}{who.name}</span
      >{#if receipt}<span class="sep">·</span><span
          class="receipt-pill is-compact {receipt.tone
            ? `tone-${receipt.tone}`
            : ''}"
          data-receipt={receipt.kind}
          title={receipt.title}>{receipt.label}</span
        >{:else if overdue}<span class="sep">·</span><span
          class="receipt-pill is-compact tone-warn"
          data-overdue={overdue.reason}>{overdue.text}</span
        >{:else if meta.text}<span class="sep">·</span><span
          class={meta.tone ? `tone-${meta.tone}` : ""}>{meta.text}</span
        >{/if}
    </span>
    {#if showWs && ws}
      <span class="thread-row-ws">
        <span class="ws-tag">
          <i class="ws-dot" style="background: var(--ws-{ws.hue})"></i>
          <span translate="no">{ws.label}</span>
        </span>
      </span>
    {/if}
  </button>
  {#if quick.length && !ui.mobile}
    <span class="thread-row-actions">
      {#each quick as kind (kind)}
        <button
          class="icon-btn"
          type="button"
          title={QUICK[kind].label}
          aria-label="{QUICK[kind].label}: {row.subject}"
          aria-haspopup={kind === "snooze" || kind === "wait" ? "menu" : undefined}
          onclick={(event) => quickAction(kind, event)}
        >
          <Icon name={QUICK[kind].icon} />
        </button>
      {/each}
    </span>
  {/if}
</div>
