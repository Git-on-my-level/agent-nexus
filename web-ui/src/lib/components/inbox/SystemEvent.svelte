<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { parseAgentIdentity } from "$lib/agentIdentity.js";
  import { duration, stampTime } from "$lib/inboxThreadModel.js";

  /**
   * Quiet one-line timeline telemetry: delivered, working, bridge offline,
   * rerouted, split off, resolved, snoozed. `live` renders the running line
   * at the end of a waiting thread.
   *
   * @type {{ entry?: any, now: number, live?: { name: string, since: number, host?: string, waking?: boolean } | null, onOpenThread?: (threadId: string) => void }}
   */
  let { entry = null, now, live = null, onOpenThread } = $props();

  const SUBTYPE = {
    delivered: { icon: "arrowR", tone: "" },
    queued: { icon: "alert", tone: "danger" },
    bridge_offline: { icon: "alert", tone: "danger" },
    offline: { icon: "alert", tone: "danger" },
    failed: { icon: "alert", tone: "danger" },
    started: { icon: "run", tone: "" },
    working: { icon: "run", tone: "" },
    rerouted: { icon: "handoff", tone: "" },
    forked: { icon: "split", tone: "" },
    split_off: { icon: "split", tone: "" },
    resolved: { icon: "done", tone: "decided" },
    reopened: { icon: "inboxIn", tone: "" },
    snoozed: { icon: "moon", tone: "" },
    mentioned: { icon: "at", tone: "" },
    ruling_applied: { icon: "book", tone: "" },
    withdrawn: { icon: "x", tone: "" },
  };

  const actor = $derived(
    entry?.actor && entry.actor.kind !== "human"
      ? parseAgentIdentity(entry.actor)
      : null,
  );
  // Core text often opens with the actor's full display already.
  const named = $derived(
    actor &&
      ![actor.full, actor.name].some((n) =>
        String(entry?.text ?? "").startsWith(n),
      ),
  );
  const kind = $derived(
    SUBTYPE[entry?.subtype] ?? { icon: "arrowR", tone: "" },
  );
  const childId = $derived(
    entry?.meta?.child_thread_id || entry?.meta?.thread_id || "",
  );
  const childSubject = $derived(
    entry?.meta?.child_subject || entry?.meta?.subject || "",
  );
</script>

{#if live}
  <div class="system-event is-live" data-component="SystemEvent" role="status">
    <i class="dot is-live"></i>
    {#if live.waking}
      <span
        >Waking <b translate="no">{live.name}</b>{live.host
          ? ` on ${live.host}`
          : ""}…</span
      >
    {:else}
      <span><b translate="no">{live.name}</b> is working on this</span>
      <span class="elapsed">{duration(now - live.since)}</span>
    {/if}
  </div>
{:else if entry}
  <div
    class={[
      "system-event",
      {
        "is-danger": kind.tone === "danger",
        "is-decided": kind.tone === "decided",
      },
    ]}
    data-component="SystemEvent"
    data-subtype={entry.subtype}
  >
    <Icon name={kind.icon} />
    <span>
      {#if named}<b translate="no" title={actor.full}>{actor.name}</b
        >{" "}{/if}{entry.text}
      {#if childId && onOpenThread}
        <button
          class="system-event-action"
          type="button"
          onclick={() => onOpenThread(childId)}
          >{childSubject || "Open thread"}</button
        >
      {/if}
    </span>
    <time datetime={entry.created_at}>{stampTime(entry.created_at, now)}</time>
  </div>
{/if}
