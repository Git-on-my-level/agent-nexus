<script>
  import { tick } from "svelte";

  import {
    describeGrantAuthority,
    grantPhrase,
    requestedGrants,
  } from "$lib/accessGrant.js";
  import { grantInfo } from "$lib/authAdminModel.js";
  import Button from "$lib/components/Button.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * One agent asking for one or more grants, with the reason it gave.
   *
   * Approving hands an agent real authority, so the confirm step names every
   * grant and what it allows, and names the host whose shared key can request
   * this agent — but only when core or the roster says which host that is.
   * Denying takes an optional reason the agent reads.
   */
  let {
    request,
    name = "",
    hostSlug = "",
    now = Date.now(),
    busy = "",
    error = "",
    onapprove = () => {},
    ondeny = () => {},
  } = $props();

  let confirming = $state("");
  let reason = $state("");
  let confirmEl = $state(null);

  let who = $derived(
    name || request?.agent_name || request?.username || "An agent",
  );
  let grants = $derived(requestedGrants(request));
  let host = $derived(String(request?.host_slug || hostSlug || "").trim());
  let highRisk = $derived(grants.some((id) => grantInfo(id).risk === "high"));
  let askedAt = $derived(
    Number.isFinite(Date.parse(request?.created_at ?? ""))
      ? request.created_at
      : "",
  );

  async function startConfirm(kind) {
    confirming = kind;
    // Clicking the trigger unmounts it; move focus onto the panel that
    // replaced it.
    await tick();
    confirmEl?.focus?.();
  }
</script>

<li
  class="px-4 py-3"
  data-access-request={request.id}
  aria-label={`Access request from ${who}`}
>
  <div class="min-w-0 space-y-1">
    <p class="text-meta font-medium text-fg">
      {who}
      <span class="font-normal text-fg-muted">wants {grantPhrase(grants)}</span>
    </p>
    <dl
      class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-0.5 text-micro"
    >
      <dt class="text-fg-subtle">Reason</dt>
      <dd class="text-fg-muted [overflow-wrap:anywhere]">
        {request.reason || "None given"}
      </dd>
      {#if host}
        <dt class="text-fg-subtle">Host</dt>
        <dd class="truncate text-fg-muted">{host}</dd>
      {/if}
      {#if askedAt}
        <dt class="text-fg-subtle">Asked</dt>
        <dd class="text-fg-muted"><Time value={askedAt} {now} /></dd>
      {/if}
    </dl>
  </div>

  {#if error}
    <p class="mt-2 text-micro text-danger-text" role="alert">{error}</p>
  {/if}

  {#if confirming === "approve"}
    <div
      class="mt-3 space-y-2 rounded-md border px-3 py-2 {highRisk
        ? 'border-danger/40'
        : 'border-line'} bg-bg"
      data-access-request-confirm
      role="group"
      aria-label="Confirm this grant"
      tabindex="-1"
      bind:this={confirmEl}
    >
      <p class="text-micro text-fg-muted">
        {describeGrantAuthority({ who, grants, hostSlug: host })}
      </p>
      <div class="flex flex-wrap gap-2">
        <Button
          variant="primary"
          size="compact"
          busy={busy === "approve"}
          disabled={Boolean(busy)}
          onclick={() => onapprove(request)}
          >{busy === "approve" ? "Granting…" : `Grant to ${who}`}</Button
        >
        <Button
          variant="ghost"
          size="compact"
          disabled={Boolean(busy)}
          onclick={() => (confirming = "")}>Cancel</Button
        >
      </div>
    </div>
  {:else if confirming === "deny"}
    <form
      class="mt-3 space-y-2 rounded-md border border-line bg-bg px-3 py-2"
      data-access-request-deny
      tabindex="-1"
      bind:this={confirmEl}
      onsubmit={(event) => {
        event.preventDefault();
        ondeny(request, reason.trim());
      }}
    >
      <label class="block text-micro text-fg-muted">
        Reason for {who} (optional)
        <input
          bind:value={reason}
          class="mt-1 w-full rounded-md border border-line bg-bg-soft px-2.5 py-1.5 text-meta text-fg"
          maxlength="4000"
          autocomplete="off"
        />
      </label>
      <div class="flex flex-wrap gap-2">
        <Button
          type="submit"
          variant="secondary"
          size="compact"
          busy={busy === "deny"}
          disabled={Boolean(busy)}
          >{busy === "deny" ? "Denying…" : "Deny request"}</Button
        >
        <Button
          variant="ghost"
          size="compact"
          disabled={Boolean(busy)}
          onclick={() => (confirming = "")}>Cancel</Button
        >
      </div>
    </form>
  {:else}
    <div class="mt-3 flex gap-2">
      <Button
        variant="secondary"
        size="compact"
        disabled={Boolean(busy)}
        onclick={() => startConfirm("approve")}>Approve…</Button
      >
      <Button
        variant="ghost"
        size="compact"
        disabled={Boolean(busy)}
        onclick={() => startConfirm("deny")}>Deny…</Button
      >
    </div>
  {/if}
</li>
