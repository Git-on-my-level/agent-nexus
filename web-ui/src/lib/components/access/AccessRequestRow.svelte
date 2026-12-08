<script>
  import { tick } from "svelte";

  import {
    describeGrantAuthority,
    grantPhrase,
    requestedGrants,
  } from "$lib/accessGrant.js";
  import { grantInfo } from "$lib/authAdminModel.js";
  import { formatWait } from "$lib/inboxMailbox.js";
  import ActorAvatar from "$lib/components/ActorAvatar.svelte";
  import Button from "$lib/components/Button.svelte";
  import Icon from "$lib/components/Icon.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * One agent asking for one or more permissions, in its own words.
   *
   * The row reads as a sentence — who, where, what, why — and then says in
   * plain language what each permission lets the agent do. Approving hands
   * over real authority, so it takes a second step that names every grant
   * and what it allows, and the host whose shared key can claim this agent
   * when core or the roster says which host that is. Denying takes an
   * optional reason the agent reads.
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
  let expiresIn = $derived.by(() => {
    const at = Date.parse(request?.expires_at ?? "");
    return Number.isFinite(at) && at > now ? formatWait(at - now) : "";
  });

  async function startConfirm(kind) {
    confirming = kind;
    // Clicking the trigger unmounts it; move focus onto the panel that
    // replaced it.
    await tick();
    confirmEl?.focus?.();
  }
</script>

<li
  class="request-row"
  data-access-request={request.id}
  aria-label={`Access request from ${who}${host ? ` on ${host}` : ""}`}
>
  <ActorAvatar
    label={who}
    seed={request.actor_id || request.principal_id}
    size="sm"
    class="mt-0.5"
  />
  <div class="min-w-0 flex-1">
    <div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
      <p class="min-w-0 text-meta text-fg [overflow-wrap:anywhere]">
        <span class="font-semibold">{who}</span>{#if host}{" "}<span
            class="text-fg-muted">on</span
          >{" "}<span class="font-medium">{host}</span>{/if}
      </p>
      {#if askedAt}
        <span
          class="text-micro text-fg-muted {confirming ? '' : 'max-sm:hidden'}"
          >asked <Time value={askedAt} {now} /></span
        >
      {/if}
    </div>
    <p class="mt-0.5 text-meta text-fg" data-access-request-wants>
      <span class="text-fg-muted">wants</span>
      <span class="font-medium">{grantPhrase(grants)}</span>
      {#if highRisk}
        <span
          class="ml-1 inline-flex translate-y-[-1px] items-center gap-1 rounded bg-warn-soft px-1.5 align-middle text-micro font-medium text-warn-text"
          ><Icon name="shield" class="h-3 w-3" />Highest risk</span
        >
      {/if}
    </p>
    <p
      class="mt-2 text-meta text-fg [overflow-wrap:anywhere]"
      data-access-request-reason
    >
      {#if request.reason}“{request.reason}”{:else}<span class="text-fg-muted"
          >No reason given.</span
        >{/if}
    </p>
    <ul class="mt-2 space-y-0.5 text-micro text-fg-muted">
      {#each grants as id (id)}
        {@const info = grantInfo(id)}
        <li class:text-warn-text={info.risk === "high"}>
          {#if grants.length > 1}<span class="font-medium text-fg"
              >{info.label}:</span
            >{" "}{/if}{info.description}
        </li>
      {/each}
    </ul>

    {#if error}
      <p class="mt-2 text-micro text-danger-text" role="alert">{error}</p>
    {/if}

    {#if confirming === "approve"}
      <div
        class="request-confirm mt-3 space-y-2"
        class:request-confirm--high={highRisk}
        data-access-request-confirm
        role="group"
        aria-label={`Confirm giving ${who} ${grantPhrase(grants)}`}
        tabindex="-1"
        bind:this={confirmEl}
      >
        <p class="text-meta font-semibold text-fg">
          Give {who}{host ? ` on ${host}` : ""}
          {grantPhrase(grants)}?
        </p>
        <p class="text-micro text-fg-muted">
          {describeGrantAuthority({
            who: host ? `${who} on ${host}` : who,
            grants,
            hostSlug: host,
          })}
        </p>
        <div class="flex flex-wrap gap-2 pt-1">
          <Button
            variant="primary"
            size="compact"
            class="max-sm:h-11 {highRisk ? 'request-confirm__high' : ''}"
            busy={busy === "approve"}
            disabled={Boolean(busy)}
            onclick={() => onapprove(request)}
            >{busy === "approve" ? "Granting…" : `Grant to ${who}`}</Button
          >
          <Button
            variant="ghost"
            size="compact"
            class="max-sm:h-11"
            disabled={Boolean(busy)}
            onclick={() => (confirming = "")}>Cancel</Button
          >
        </div>
      </div>
    {:else if confirming === "deny"}
      <form
        class="request-confirm mt-3 space-y-2"
        data-access-request-deny
        tabindex="-1"
        bind:this={confirmEl}
        onsubmit={(event) => {
          event.preventDefault();
          ondeny(request, reason.trim());
        }}
      >
        <label class="block text-micro font-medium text-fg-muted">
          Tell {who} why (optional)
          <input
            bind:value={reason}
            class="mt-1 w-full rounded-md border border-line bg-bg-soft px-2.5 py-1.5 text-meta text-fg placeholder:text-fg-subtle max-sm:h-11"
            maxlength="4000"
            autocomplete="off"
            placeholder="e.g. Use the release bot for this"
          />
        </label>
        <div class="flex flex-wrap gap-2">
          <Button
            type="submit"
            variant="secondary"
            size="compact"
            class="max-sm:h-11"
            busy={busy === "deny"}
            disabled={Boolean(busy)}
            >{busy === "deny" ? "Denying…" : "Deny request"}</Button
          >
          <Button
            variant="ghost"
            size="compact"
            class="max-sm:h-11"
            disabled={Boolean(busy)}
            onclick={() => (confirming = "")}>Cancel</Button
          >
        </div>
      </form>
    {:else}
      <div class="mt-3 flex flex-wrap items-center gap-2">
        <Button
          variant="secondary"
          size="compact"
          class="max-sm:h-11 max-sm:px-4"
          disabled={Boolean(busy)}
          onclick={() => startConfirm("approve")}>Approve…</Button
        >
        <Button
          variant="ghost"
          size="compact"
          class="max-sm:h-11 max-sm:px-4"
          disabled={Boolean(busy)}
          onclick={() => startConfirm("deny")}>Deny…</Button
        >
        {#if expiresIn || askedAt}
          <span class="ml-auto text-right text-micro text-fg-muted">
            {#if askedAt}<span class="block sm:hidden"
                >asked <Time value={askedAt} {now} /></span
              >{/if}
            {#if expiresIn}<span class="block">expires in {expiresIn}</span
              >{/if}
          </span>
        {/if}
      </div>
    {/if}
  </div>
</li>

<style>
  .request-row {
    display: flex;
    gap: 0.75rem;
    padding: 1rem;
  }
  @media (max-width: 639px) {
    .request-row {
      padding-block: 0.75rem;
    }
  }
  .request-confirm {
    padding: 0.75rem;
    border-radius: var(--radius-md);
    background: var(--bg);
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .request-confirm:focus {
    outline: none;
  }
  .request-confirm--high {
    background: var(--warn-soft);
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--warn) 45%, transparent);
  }
  /* The highest-risk grant confirms in the same amber as the grant panel. */
  .request-confirm :global(.request-confirm__high) {
    background: color-mix(in srgb, var(--warn) 62%, #1a1206);
  }
  .request-confirm :global(.request-confirm__high:hover) {
    background: color-mix(in srgb, var(--warn) 74%, #1a1206);
  }
</style>
