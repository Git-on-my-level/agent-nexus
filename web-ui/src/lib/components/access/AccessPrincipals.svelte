<script>
  import { accessErrorMessage } from "$lib/accessErrors.js";
  import ActorAvatar from "$lib/components/ActorAvatar.svelte";
  import Button from "$lib/components/Button.svelte";
  import ConfirmModal from "$lib/components/ConfirmModal.svelte";
  import CopyableId from "$lib/components/CopyableId.svelte";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Time from "$lib/time/Time.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import Section from "$lib/components/page/Section.svelte";
  import Tag from "$lib/components/page/Tag.svelte";

  /**
   * People, open invites and standalone agents: every principal that is not
   * an agent on a host. The page reads the complete principal list (every
   * page, bounded), so neither list is cut at the first page. `view` picks
   * which half renders: Access shows people on its People tab and the
   * standalone agents under Agents.
   */
  let {
    view = "all",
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

{#if view !== "standalone"}
  <Section label="People" count={humans.length || null} id="people">
    {#snippet action()}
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
    {/snippet}

    {#if hostedMode}
      <p class="mb-2 text-meta text-secondary">
        To invite a person, go to
        <a
          class="font-medium text-accent-text hover:underline"
          href={peoplePath}>{peopleLabel}</a
        >.
      </p>
    {/if}
    {#if inviteError}
      <div class="mb-2">
        <Callout tone="danger" role="alert">{inviteError}</Callout>
      </div>
    {/if}
    {#if createdInviteToken}
      <div class="mb-3" data-invite-token-banner>
        <Callout
          icon="check"
          role="status"
          onDismiss={() => (createdInviteToken = "")}
        >
          <p>
            Invite created. Send this one-time token to the person; they paste
            it under “Join with an invite token” when they sign in. It is not
            shown again.
          </p>
          <div
            class="mt-2 flex items-center gap-1 rounded-md bg-elevated px-2 py-1.5"
          >
            <code
              class="min-w-0 flex-1 break-all font-mono text-micro text-primary"
              >{createdInviteToken}</code
            >
            <CopyButton value={createdInviteToken} label="Copy token" />
          </div>
        </Callout>
      </div>
    {/if}

    {#if status === "error"}
      <Callout tone="danger">{error}</Callout>
    {:else if forbidden}
      <p class="pg-section-quiet" data-principals-forbidden>
        Only workspace administrators can see the people in this workspace.
      </p>
    {:else if status === "ready"}
      {#if humans.length}
        <ul class="pg-list">
          {#each humans as principal (principal.agent_id)}
            {@const name = nameOf(principal)}
            {@const isYou = principal.agent_id === selfId}
            <li
              class="access-row max-sm:min-h-14"
              class:opacity-50={principal.revoked}
              data-principal={principal.agent_id}
            >
              <ActorAvatar label={name} seed={principal.agent_id} size="xs" />
              <div class="min-w-0 flex-1">
                <p
                  class="truncate text-meta font-medium text-primary"
                  use:tooltip={{ text: name, ifClipped: true }}
                >
                  {name}
                  {#if isYou}<span
                      class="ml-1 text-micro font-normal text-tertiary"
                      >(you)</span
                    >{/if}
                </p>
                <p
                  class="flex min-w-0 items-center gap-1.5 overflow-hidden text-micro text-tertiary"
                >
                  <span>joined <Time value={principal.created_at} {now} /></span
                  >
                  {#if principal.last_seen_at}
                    <span aria-hidden="true">·</span>
                    <span
                      >seen <Time value={principal.last_seen_at} {now} /></span
                    >
                  {/if}
                  <span aria-hidden="true">·</span>
                  <CopyableId
                    value={principal.agent_id}
                    label="Copy principal id"
                  />
                </p>
              </div>
              {#if principal.revoked}
                <Tag text="Revoked" tone="danger" />
              {:else if principal.auth_method === "passkey"}
                <span class="max-sm:hidden"
                  ><Tag text="Passkey" title="Signs in with a passkey" /></span
                >
              {/if}
              {#if !principal.revoked && !isYou}
                <button
                  class="access-row-action text-danger-text"
                  type="button"
                  onclick={() => startRevoke(principal)}
                  >{activeHumanCount === 1 ? "Break glass…" : "Revoke…"}</button
                >
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <EmptyState icon="user" text="No people yet." />
      {/if}
      {#if incomplete}
        <p class="mt-2 text-micro text-danger-text" data-principals-incomplete>
          Couldn’t read every principal; people past the first pages may be
          missing.
        </p>
      {/if}
    {/if}
  </Section>

  {#if status === "ready" && !forbidden && invites.length}
    <Section label="Open invites" count={invites.length}>
      <ul class="pg-list">
        {#each invites as entry (entry.id)}
          <li class="access-row" data-invite={entry.id}>
            <span class="min-w-0 flex-1 text-meta text-secondary"
              >Invite created <Time value={entry.created_at} {now} /></span
            >
            <CopyableId value={entry.id} label="Copy invite id" />
            <button
              class="access-row-action text-danger-text disabled:opacity-50"
              type="button"
              disabled={revokingInviteId === entry.id}
              onclick={() =>
                (revokeInviteConfirm = { open: true, id: entry.id })}
              >{revokingInviteId === entry.id ? "Revoking…" : "Revoke"}</button
            >
          </li>
        {/each}
      </ul>
    </Section>
  {/if}
{/if}

{#if view !== "people" && standalone.length}
  <Section label="Standalone agents" count={standalone.length}>
    <p class="mb-2 text-micro text-tertiary">
      Registered before hosts and not adopted by one. They keep working until
      revoked; enroll their machine to bring them under a host.
    </p>
    <ul class="pg-list">
      {#each standalone as principal (principal.agent_id)}
        <li class="access-row" data-standalone-agent={principal.agent_id}>
          <div class="min-w-0 flex-1">
            <a
              class="truncate text-meta font-medium text-primary hover:underline"
              use:tooltip={{ text: nameOf(principal), ifClipped: true }}
              href={workspaceHref(
                `/agents/${encodeURIComponent(principal.username || principal.agent_id)}`,
              )}>{nameOf(principal)}</a
            >
            <p
              class="flex min-w-0 items-center gap-1.5 overflow-hidden text-micro text-tertiary"
            >
              <span>@{principal.username}</span>
              <span aria-hidden="true">·</span>
              <CopyableId value={principal.agent_id} label="Copy agent id" />
            </p>
          </div>
          <span class="max-sm:hidden"><Tag text="Standalone" /></span>
          {#if onopen}
            <button
              class="access-row-action text-primary"
              type="button"
              onclick={() => onopen(principal)}
              >Edit access for {nameOf(principal)}</button
            >
          {/if}
          <button
            class="access-row-action text-danger-text"
            type="button"
            onclick={() => startRevoke(principal)}>Revoke…</button
          >
        </li>
      {/each}
    </ul>
  </Section>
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
      <span class="mb-1.5 block text-micro text-secondary">Lockout reason</span>
      <input
        bind:value={lockoutReason}
        class="w-full rounded-md border border-edge bg-elevated px-2.5 py-1.5 text-meta text-primary"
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

<style>
  .access-row {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--space-10);
    min-height: 44px;
    padding: var(--space-6) var(--space-8);
    border-radius: var(--radius-sm);
  }
  .access-row:hover {
    background: var(--bg-hover);
  }
  .access-row::after {
    content: "";
    position: absolute;
    left: var(--space-8);
    right: var(--space-8);
    bottom: 0;
    border-bottom: 1px solid var(--border-subtle);
  }
  .access-row:last-child::after,
  .access-row:hover::after {
    border-bottom-color: transparent;
  }
  .access-row-action {
    flex: none;
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
  }
  .access-row-action:hover {
    text-decoration: underline;
  }
  @media (max-width: 639px) {
    .access-row-action {
      min-height: 44px;
    }
  }
</style>
