<script>
  import { accessErrorMessage } from "$lib/accessErrors.js";
  import ActorAvatar from "$lib/components/ActorAvatar.svelte";
  import Button from "$lib/components/Button.svelte";
  import ConfirmModal from "$lib/components/ConfirmModal.svelte";
  import CopyableId from "$lib/components/CopyableId.svelte";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Time from "$lib/time/Time.svelte";

  /**
   * People, open invites and standalone agents: every principal that is not
   * an agent on a host. The page reads the complete principal list (every
   * page, bounded), so neither list is cut at the first page.
   */
  let {
    humans = [],
    standalone = [],
    invites = [],
    activeHumanCount = 0,
    selfId = "",
    hostedMode = false,
    peoplePath = "/",
    peopleLabel = "your account",
    status = "idle",
    error = "",
    forbidden = false,
    incomplete = false,
    now = Date.now(),
    workspaceHref = (path) => path,
    nameOf = (principal) => principal?.username ?? "",
    oninvite = async () => "",
    onrevokeinvite = async () => {},
    onrevokeprincipal = async () => {},
    onopen = undefined,
  } = $props();

  let creatingInvite = $state(false);
  let inviteError = $state("");
  let createdInviteToken = $state("");
  let revokingInviteId = $state("");
  let revokeInviteConfirm = $state({ open: false, id: "" });

  let target = $state(null);
  let busy = $state(false);
  let revokeError = $state("");
  let lockout = $state(false);
  let lockoutReason = $state("");

  async function invite() {
    creatingInvite = true;
    inviteError = "";
    createdInviteToken = "";
    try {
      createdInviteToken = (await oninvite()) ?? "";
    } catch (cause) {
      inviteError = accessErrorMessage(cause, "The invite was not created.");
    } finally {
      creatingInvite = false;
    }
  }

  async function withdrawInvite(id) {
    revokingInviteId = id;
    inviteError = "";
    try {
      await onrevokeinvite(id);
    } catch (cause) {
      inviteError = accessErrorMessage(cause, "The invite was not revoked.");
    } finally {
      revokingInviteId = "";
    }
  }

  function startRevoke(principal) {
    target = principal;
    revokeError = "";
    lockoutReason = "";
    lockout = Boolean(
      principal?.principal_kind === "human" && activeHumanCount === 1,
    );
  }

  function cancelRevoke() {
    target = null;
    busy = false;
    revokeError = "";
    lockoutReason = "";
    lockout = false;
  }

  async function confirmRevoke() {
    if (!target) return;
    if (lockout && !lockoutReason.trim()) return;
    busy = true;
    revokeError = "";
    try {
      await onrevokeprincipal(
        target.agent_id,
        lockout
          ? {
              allow_human_lockout: true,
              human_lockout_reason: lockoutReason.trim(),
            }
          : {},
      );
      cancelRevoke();
    } catch (cause) {
      const details = String(cause?.details ?? "");
      if (
        !lockout &&
        (details.includes("last_active_principal") || cause?.status === 409)
      ) {
        lockout = true;
        busy = false;
        return;
      }
      revokeError = accessErrorMessage(cause, "Access was not revoked.");
      busy = false;
    }
  }
</script>

<section id="people" class="scroll-mt-20" aria-labelledby="people-title">
  <div class="mb-2 flex items-baseline justify-between gap-3">
    <h2 id="people-title" class="text-meta font-semibold text-fg">
      People
      {#if humans.length}
        <span class="ml-1 font-normal text-fg-muted">{humans.length}</span>
      {/if}
    </h2>
    {#if !hostedMode}
      <Button
        variant="secondary"
        size="compact"
        class="max-sm:h-11"
        busy={creatingInvite}
        onclick={invite}
        >{creatingInvite ? "Creating invite…" : "Invite a person"}</Button
      >
    {/if}
  </div>

  {#if hostedMode}
    <p class="mb-2 text-micro text-fg-muted">
      To invite a person, go to
      <a
        class="font-medium text-accent-text hover:text-accent-text"
        href={peoplePath}>{peopleLabel}</a
      >.
    </p>
  {/if}
  {#if inviteError}
    <p
      class="mb-2 rounded-md bg-danger-soft px-3 py-2 text-micro text-danger-text"
      role="alert"
    >
      {inviteError}
    </p>
  {/if}
  {#if createdInviteToken}
    <div
      class="mb-2 space-y-2 rounded-md border border-ok bg-ok-soft px-3 py-2.5"
      role="status"
      data-invite-token-banner
    >
      <div class="flex items-start justify-between gap-3">
        <p class="text-micro text-ok-text">
          Invite created. Send this one-time token to the person; they paste it
          under “Join with an invite token” when they sign in. It is not shown
          again.
        </p>
        <button
          class="shrink-0 text-micro text-fg-muted hover:text-fg"
          type="button"
          onclick={() => (createdInviteToken = "")}>Dismiss</button
        >
      </div>
      <div class="flex items-center gap-1 rounded bg-bg px-2 py-1.5">
        <code class="min-w-0 flex-1 break-all font-mono text-micro text-fg"
          >{createdInviteToken}</code
        >
        <CopyButton value={createdInviteToken} label="Copy token" />
      </div>
    </div>
  {/if}

  {#if status === "error"}
    <p class="rounded-md bg-danger-soft px-3 py-2 text-meta text-danger-text">
      {error}
    </p>
  {:else if forbidden}
    <p class="text-meta text-fg-muted" data-principals-forbidden>
      Only workspace administrators can see the people in this workspace.
    </p>
  {:else if status === "ready"}
    <ul class="overflow-hidden rounded-md border border-line bg-bg-soft">
      {#each humans as principal (principal.agent_id)}
        {@const name = nameOf(principal)}
        {@const isYou = principal.agent_id === selfId}
        <li
          class="flex items-center gap-3 border-t border-line-subtle px-4 py-2 first:border-t-0 max-sm:min-h-14 {principal.revoked
            ? 'opacity-50'
            : ''}"
          data-principal={principal.agent_id}
        >
          <ActorAvatar label={name} seed={principal.agent_id} size="xs" />
          <div class="min-w-0 flex-1">
            <p class="truncate text-meta text-fg">
              {name}
              {#if isYou}<span class="ml-1 text-micro text-fg-muted">(you)</span
                >{/if}
              {#if principal.revoked}<span
                  class="ml-1 rounded bg-danger-soft px-1.5 py-0.5 text-micro text-danger-text"
                  >Revoked</span
                >{/if}
            </p>
            <p class="flex items-center gap-1.5 text-micro text-fg-muted">
              <span>joined <Time value={principal.created_at} {now} /></span>
              {#if principal.last_seen_at}
                <span aria-hidden="true">·</span>
                <span>seen <Time value={principal.last_seen_at} {now} /></span>
              {/if}
              <span aria-hidden="true">·</span>
              <CopyableId
                value={principal.agent_id}
                label="Copy principal id"
              />
            </p>
          </div>
          {#if !principal.revoked && !isYou}
            <button
              class="shrink-0 text-micro text-danger-text hover:underline max-sm:min-h-11"
              type="button"
              onclick={() => startRevoke(principal)}
              >{activeHumanCount === 1 ? "Break glass…" : "Revoke…"}</button
            >
          {/if}
        </li>
      {:else}
        <li class="px-4 py-3 text-meta text-fg-muted">No people yet.</li>
      {/each}
    </ul>
    {#if incomplete}
      <p class="mt-2 text-micro text-danger-text" data-principals-incomplete>
        Couldn’t read every principal; people past the first pages may be
        missing.
      </p>
    {/if}

    {#if invites.length}
      <p class="mb-1 mt-3 text-micro font-medium text-fg-muted">Open invites</p>
      <ul
        class="overflow-hidden rounded-md border border-line-subtle text-micro"
      >
        {#each invites as entry (entry.id)}
          <li
            class="flex items-center gap-3 border-t border-line-subtle px-3 py-1.5 first:border-t-0"
            data-invite={entry.id}
          >
            <span class="text-fg-muted"
              >Invite created <Time value={entry.created_at} {now} /></span
            >
            <CopyableId value={entry.id} label="Copy invite id" />
            <button
              class="ml-auto shrink-0 text-danger-text hover:underline disabled:opacity-50 max-sm:min-h-11"
              type="button"
              disabled={revokingInviteId === entry.id}
              onclick={() =>
                (revokeInviteConfirm = { open: true, id: entry.id })}
              >{revokingInviteId === entry.id ? "Revoking…" : "Revoke"}</button
            >
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

{#if standalone.length}
  <section aria-labelledby="standalone-title">
    <h2 id="standalone-title" class="mb-1 text-meta font-semibold text-fg">
      Standalone agents
      <span class="ml-1 font-normal text-fg-muted">{standalone.length}</span>
    </h2>
    <p class="mb-2 text-micro text-fg-muted">
      Registered before hosts and not adopted by one. They keep working until
      revoked; enroll their machine to bring them under a host.
    </p>
    <ul class="overflow-hidden rounded-md border border-line bg-bg-soft">
      {#each standalone as principal (principal.agent_id)}
        <li
          class="flex items-center gap-3 border-t border-line-subtle px-4 py-2 first:border-t-0"
          data-standalone-agent={principal.agent_id}
        >
          <div class="min-w-0 flex-1">
            <a
              class="truncate text-meta text-fg hover:underline"
              href={workspaceHref(
                `/agents/${encodeURIComponent(principal.username || principal.agent_id)}`,
              )}>{nameOf(principal)}</a
            >
            <p class="flex items-center gap-1.5 text-micro text-fg-muted">
              <span>@{principal.username}</span>
              <span aria-hidden="true">·</span>
              <CopyableId value={principal.agent_id} label="Copy agent id" />
            </p>
          </div>
          {#if onopen}
            <button
              class="shrink-0 text-micro text-fg hover:underline max-sm:min-h-11"
              type="button"
              onclick={() => onopen(principal)}
              >Edit access for {nameOf(principal)}</button
            >
          {/if}
          <button
            class="shrink-0 text-micro text-danger-text hover:underline max-sm:min-h-11"
            type="button"
            onclick={() => startRevoke(principal)}>Revoke…</button
          >
        </li>
      {/each}
    </ul>
  </section>
{/if}

<ConfirmModal
  open={Boolean(target)}
  title={lockout
    ? "Last person with access"
    : `Revoke ${target ? nameOf(target) : ""}`}
  message={lockout
    ? `Revoking ${target ? nameOf(target) : ""} locks every person out of this workspace. Type the principal id and give a reason to continue. This is audit-logged.`
    : "They lose access to this workspace now. Their history stays. This is audit-logged."}
  confirmLabel={lockout ? "Allow lockout and revoke" : "Revoke access"}
  busyLabel="Revoking…"
  variant="danger"
  {busy}
  typedConfirmation={lockout ? (target?.agent_id ?? "") : ""}
  confirmBlocked={lockout && lockoutReason.trim() === ""}
  error={revokeError}
  onconfirm={confirmRevoke}
  oncancel={cancelRevoke}
>
  {#if lockout}
    <label class="mt-3 block">
      <span class="mb-1.5 block text-micro text-fg-muted">Lockout reason</span>
      <input
        bind:value={lockoutReason}
        class="w-full rounded-md border border-line bg-bg px-2.5 py-1.5 text-meta text-fg"
        id="principal-lockout-reason"
        placeholder="Explain the recovery path"
        type="text"
        autocomplete="off"
      />
    </label>
  {/if}
</ConfirmModal>

<ConfirmModal
  open={revokeInviteConfirm.open}
  title="Revoke invite"
  message="This invite stops working and can no longer be used to join the workspace."
  confirmLabel="Revoke"
  variant="danger"
  busy={revokingInviteId === revokeInviteConfirm.id}
  onconfirm={() => {
    void withdrawInvite(revokeInviteConfirm.id);
    revokeInviteConfirm = { open: false, id: "" };
  }}
  oncancel={() => {
    revokeInviteConfirm = { open: false, id: "" };
  }}
/>
