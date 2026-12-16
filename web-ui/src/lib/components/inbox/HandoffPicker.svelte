<script>
  import { onMount, tick } from "svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import HostTag from "$lib/components/page/HostTag.svelte";
  import { compactHostLabels, parseAgentIdentity } from "$lib/agentIdentity.js";
  import { presenceOf } from "$lib/inboxThreadModel.js";
  import { isActiveAgent } from "$lib/inboxRecipientFallback.js";

  /**
   * Inline picker for "Hand off to agent": the workspace's active agents,
   * online first, with the deterministic fallback agent preselected. Core
   * assigns the loop to the chosen agent and notifies it.
   *
   * @type {{
   *   agents: any[],
   *   preselect?: string,
   *   busy?: boolean,
   *   now?: number,
   *   onConfirm: (id: string, name: string) => void,
   *   onCancel: () => void,
   * }}
   */
  let {
    agents,
    preselect = "",
    busy = false,
    now = Date.now(),
    onConfirm,
    onCancel,
  } = $props();

  const name = `handoff-${Math.random().toString(36).slice(2, 8)}`;
  const choices = $derived(
    (agents ?? [])
      .filter((a) => isActiveAgent(a, now))
      .map((a, i) => ({ a, i }))
      .sort(
        (x, y) =>
          Number(y.a.wake_state === "online") -
            Number(x.a.wake_state === "online") || x.i - y.i,
      )
      .map(({ a }) => a),
  );
  const peers = $derived(compactHostLabels(choices));
  let picked = $state("");
  const selected = $derived(
    choices.find((a) => a.id === picked) ??
      choices.find((a) => a.id === preselect) ??
      choices[0] ??
      null,
  );

  let root = $state(null);
  // Opening the picker moves focus to the chosen agent, so arrow keys and
  // Enter work straight away.
  onMount(() => {
    void tick().then(() =>
      root?.querySelector("input:checked")?.focus({ preventScroll: true }),
    );
  });

  /** Enter hands off to the focused choice; Escape closes the picker. */
  function onKeydown(event) {
    if (event.key === "Escape") {
      event.stopPropagation();
      onCancel();
    } else if (event.key === "Enter") {
      event.preventDefault();
      confirm();
    }
  }

  function confirm() {
    if (!selected || busy) return;
    onConfirm(selected.id, parseAgentIdentity(selected).name);
  }
</script>

<div class="handoff-picker" data-component="HandoffPicker" bind:this={root}>
  <p class="handoff-picker-head" id="{name}-label">
    <Icon name="handoff" />Hand off to
  </p>
  {#if choices.length}
    <div
      class="handoff-picker-list"
      role="radiogroup"
      aria-labelledby="{name}-label"
    >
      {#each choices as a (a.id)}
        {@const who = parseAgentIdentity(a)}
        <label class="handoff-choice" class:is-selected={selected?.id === a.id}>
          <input
            type="radio"
            {name}
            value={a.id}
            checked={selected?.id === a.id}
            onchange={() => (picked = a.id)}
            onkeydown={onKeydown}
          />
          <i class="dot {presenceOf(a).dot}" aria-hidden="true"></i>
          <span
            class="handoff-choice-name"
            translate="no"
            use:tooltip={{ text: who.full, ifClipped: true }}>{who.name}</span
          >
          {#if who.host}<span class="handoff-choice-host"
              ><HostTag
                host={who.host}
                display={a.host_display}
                {peers}
                strong
              /></span
            >{/if}
          <span class="handoff-choice-state">{presenceOf(a).label}</span>
        </label>
      {/each}
    </div>
    <div class="handoff-picker-actions">
      <button class="btn btn-sm btn-ghost" type="button" onclick={onCancel}
        >Cancel</button
      >
      <button
        class="btn btn-sm btn-primary"
        type="button"
        disabled={!selected || busy}
        onclick={confirm}
        data-handoff-confirm
        >Hand off to {selected
          ? parseAgentIdentity(selected).name
          : "agent"}</button
      >
    </div>
  {:else}
    <p class="handoff-picker-empty" role="status">
      No active agents to hand this loop to.
      <button class="text-btn" type="button" onclick={onCancel}>Close</button>
    </p>
  {/if}
</div>
