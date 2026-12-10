<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    agentChoiceLabel,
    agentLabel,
    stampTime,
    waitState,
  } from "$lib/inboxThreadModel.js";
  import { inboxContext } from "./inboxContext.js";

  /**
   * Under the reader's last reply when its wake failed. The reply is saved in
   * the thread; only the agent did not pick it up. Offers a re-wake (never a
   * re-post), a one-click hand-off to an online agent, and the raw details.
   *
   * @type {{ row: any, now: number }}
   */
  let { row, now } = $props();

  const { store, actions, openMenu } = inboxContext();

  const wait = $derived(waitState(row, now));
  const owner = $derived(row.owner_agent ?? null);
  const name = $derived(agentLabel(owner));
  $effect(() => {
    if (row.workspaceKey) void store.ensureAllAgents(row.workspaceKey);
  });
  const agents = $derived(store.agentsFor(row.workspaceKey));
  const alt = $derived(
    agents.find((a) => a.wake_state === "online" && a.id !== owner?.id) ?? null,
  );
  const altLabel = $derived(alt ? agentChoiceLabel(alt, owner, agents) : "");
  const why = $derived(
    wait.code === "runtime_auth_failed"
      ? "it needs to sign in on its host"
      : wait.reason || "the wake did not start",
  );
  let details = $state(false);
</script>

<section
  class="delivery-notice"
  data-component="DeliveryNotice"
  data-failure-code={wait.code || undefined}
  aria-label="Delivery"
>
  <p class="delivery-saved">
    <Icon name="check" />Your reply is in the thread.
  </p>
  <p class="delivery-failed" role="status">
    <Icon name="alert" /><span
      ><b translate="no">{name}</b> didn't pick it up — {why}.</span
    >
  </p>
  <div class="delivery-actions">
    {#if wait.retry}
      <button
        class="btn btn-sm"
        type="button"
        data-action="retry-wake"
        title={wait.retryHint}
        onclick={() => void actions.retryDelivery(row.key)}>{wait.retry}</button
      >
    {/if}
    {#if alt}
      <button
        class="btn btn-sm"
        type="button"
        data-action="hand-to"
        onclick={() => void actions.reroute(alt.id, row.key)}
      >
        <Icon name="handoff" />Hand to {altLabel}
      </button>
    {/if}
    <button
      class="text-btn"
      type="button"
      aria-haspopup="menu"
      aria-expanded="false"
      data-action="other-agent"
      onclick={(event) => openMenu("to", event.currentTarget, { key: row.key })}
      >Other…</button
    >
    <button
      class="text-btn delivery-details-toggle"
      type="button"
      aria-expanded={details}
      onclick={() => (details = !details)}
      >Details<Icon name={details ? "chevU" : "chevD"} /></button
    >
  </div>
  {#if details}
    <dl class="delivery-details">
      <dt>Failure</dt>
      <dd><code>{wait.code || "unknown"}</code></dd>
      {#if wait.host}<dt>Host</dt>
        <dd translate="no">{wait.host}</dd>{/if}
      {#if wait.failedAt}<dt>When</dt>
        <dd>
          <time datetime={wait.failedAt}>{stampTime(wait.failedAt, now)}</time>
        </dd>{/if}
    </dl>
  {/if}
</section>
