<script>
  import { agentKindLabel, agentRuntimeLabel } from "$lib/agentPresence.js";
  import { coreClient } from "$lib/coreClient";
  import AgentBridgeIndicator from "$lib/components/agents/AgentBridgeIndicator.svelte";
  import Button from "$lib/components/Button.svelte";
  import CopyableId from "$lib/components/CopyableId.svelte";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Time from "$lib/time/Time.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";

  /**
   * The agent's identity as a key-value list with hairlines, and the two
   * management actions (exclude on its host, revoke) for a signed-in human.
   *
   * @type {{
   *   agent: any,
   *   host?: any,
   *   principal?: any,
   *   canManage?: boolean,
   *   now: number,
   *   workspaceHref: (path: string) => string,
   *   onRevoked?: () => void | Promise<void>,
   * }}
   */
  let {
    agent,
    host = $bindable(null),
    principal = null,
    canManage = false,
    now,
    workspaceHref,
    onRevoked = () => {},
  } = $props();

  let excludeOpen = $state(false);
  let excluding = $state(false);
  let excludeError = $state("");
  let revokeOpen = $state(false);
  let revoking = $state(false);
  let revokeError = $state("");

  let hostHref = $derived(
    agent.host_slug
      ? workspaceHref(`/access#host-${encodeURIComponent(agent.host_slug)}`)
      : "",
  );
  let hostExcludes = $derived(
    Boolean(agent?.name && host?.excluded_names?.includes(agent.name)),
  );
  let runtime = $derived(agentRuntimeLabel(agent));

  async function excludeOnHost() {
    if (!agent?.host_id || !agent?.name) return;
    excluding = true;
    excludeError = "";
    try {
      const current = await coreClient.getHost(agent.host_id);
      const names = new Set(current?.host?.excluded_names ?? []);
      names.add(agent.name);
      const result = await coreClient.patchHost(agent.host_id, {
        excluded_names: [...names],
      });
      host = result?.host ?? host;
      excludeOpen = false;
    } catch (patchError) {
      excludeError =
        patchError?.details ||
        (patchError instanceof Error ? patchError.message : "") ||
        "The exclusion was not saved.";
    } finally {
      excluding = false;
    }
  }

  async function revokeAgent() {
    if (!agent?.id) return;
    revoking = true;
    revokeError = "";
    try {
      await coreClient.revokePrincipal(agent.id, {});
      revokeOpen = false;
      await onRevoked();
    } catch (revokeFailure) {
      revokeError =
        revokeFailure?.details ||
        (revokeFailure instanceof Error ? revokeFailure.message : "") ||
        "The agent was not revoked.";
    } finally {
      revoking = false;
    }
  }
</script>

{#snippet row(label)}
  <dt class="text-tertiary">{label}</dt>
{/snippet}

<aside class="min-w-0 text-sm" aria-labelledby="agent-identity">
  <h2 id="agent-identity" class="pg-section-label mb-1.5">Identity</h2>
  <dl class="agent-kv">
    <div>
      {@render row("Handle")}
      <dd class="inline-flex min-w-0 items-center gap-0.5">
        <span
          class="truncate"
          translate="no"
          use:tooltip={{ text: `@${agent.handle}`, ifClipped: true }}
          >@{agent.handle}</span
        >
        <CopyButton value={`@${agent.handle}`} label="Copy handle" iconOnly />
      </dd>
    </div>
    <div>
      {@render row("Host")}
      <dd
        class="min-w-0 truncate"
        use:tooltip={{
          text: hostHref ? host?.display_name || agent.host_slug : "",
          ifClipped: true,
        }}
      >
        {#if hostHref}
          <a class="hover:underline" href={hostHref}
            >{host?.display_name || agent.host_slug}</a
          >
        {:else}
          <span class="text-secondary">None (standalone)</span>
        {/if}
      </dd>
    </div>
    {#if host}
      <div>
        {@render row("Machine")}
        <dd
          class="min-w-0 truncate text-secondary"
          use:tooltip={{
            text: `${host.os_user}@${host.hostname}`,
            ifClipped: true,
          }}
        >
          {host.os_user}@{host.hostname}
        </dd>
      </div>
    {/if}
    <div>
      {@render row("Bridge")}
      <dd><AgentBridgeIndicator online={agent.bridge_online} showLabel /></dd>
    </div>
    <div>
      {@render row("Runtime")}
      <dd class="text-secondary">
        {agent.name}
        <span class="text-tertiary"
          >({agentKindLabel(agent)}{runtime && runtime !== agent.name
            ? ` · ${runtime}`
            : ""})</span
        >
      </dd>
    </div>
    <div>
      {@render row("Identity")}
      <dd class="text-secondary">
        {agent.identity_kind === "adopted"
          ? "Adopted into host"
          : agent.identity_kind === "standalone"
            ? "Standalone (legacy)"
            : "Derived from host"}
      </dd>
    </div>
    <div>
      {@render row("Last signal")}
      <dd class="text-secondary">
        {#if agent.last_signal_at}<Time
            value={agent.last_signal_at}
            {now}
          />{:else}Never{/if}
      </dd>
    </div>
    {#if principal?.created_at}
      <div>
        {@render row("Created")}
        <dd class="text-secondary">
          <Time value={principal.created_at} {now} />
        </dd>
      </div>
    {/if}
    <div>
      {@render row("Agent ID")}
      <dd class="min-w-0">
        <CopyableId value={agent.id} label="Copy agent id" />
      </dd>
    </div>
    {#if agent.actor_id && agent.actor_id !== agent.id}
      <div>
        {@render row("Actor ID")}
        <dd class="min-w-0">
          <CopyableId value={agent.actor_id} label="Copy actor id" />
        </dd>
      </div>
    {/if}
  </dl>

  {#if canManage && !agent.revoked_at}
    <div class="mt-4 space-y-2 text-xs">
      {#if agent.host_id}
        {#if hostExcludes}
          <p class="text-secondary">
            {agent.host_slug} may not act as {agent.name}.
            <a class="text-accent-text hover:underline" href={hostHref}
              >Edit exclusions</a
            >
          </p>
        {:else if excludeOpen}
          <div class="space-y-2" data-agent-exclude-confirm>
            <p class="text-secondary">
              {agent.host_slug} will no longer be able to act as
              {agent.name}. Its open sessions end now; its history stays.
            </p>
            {#if excludeError}
              <p class="text-danger-text" role="alert">{excludeError}</p>
            {/if}
            <div class="flex gap-2">
              <Button
                variant="destructive"
                size="compact"
                busy={excluding}
                onclick={excludeOnHost}
              >
                {excluding ? "Excluding…" : `Exclude ${agent.name}`}
              </Button>
              <Button
                variant="ghost"
                size="compact"
                onclick={() => (excludeOpen = false)}>Cancel</Button
              >
            </div>
          </div>
        {:else}
          <button
            class="text-primary hover:underline"
            type="button"
            onclick={() => (excludeOpen = true)}
            >Exclude on {agent.host_slug}…</button
          >
          <p class="text-tertiary">
            To cut off every agent on the machine, revoke the host in
            <a class="text-secondary hover:underline" href={hostHref}>Access</a
            >.
          </p>
        {/if}
      {/if}
      <div data-agent-revoke>
        {#if revokeOpen}
          <div class="space-y-2">
            <p class="text-secondary">
              {#if agent.host_id}
                Permanent: {agent.handle} can never act again and
                {agent.host_slug} cannot use the name {agent.name}. Its history
                stays. To pause it instead, exclude it.
              {:else}
                {agent.handle} loses access now. Its history stays.
              {/if}
            </p>
            {#if revokeError}
              <p class="text-danger-text" role="alert">{revokeError}</p>
            {/if}
            <div class="flex gap-2">
              <Button
                variant="destructive"
                size="compact"
                busy={revoking}
                onclick={revokeAgent}
                >{revoking ? "Revoking…" : "Revoke agent"}</Button
              >
              <Button
                variant="ghost"
                size="compact"
                onclick={() => (revokeOpen = false)}>Cancel</Button
              >
            </div>
          </div>
        {:else}
          <button
            class="text-danger-text hover:underline"
            type="button"
            onclick={() => (revokeOpen = true)}>Revoke agent…</button
          >
        {/if}
      </div>
    </div>
  {/if}
</aside>

<style>
  .agent-kv > div {
    display: grid;
    grid-template-columns: 6.5rem minmax(0, 1fr);
    gap: 0.75rem;
    align-items: baseline;
    padding: 0.4375rem 0;
    border-top: 1px solid var(--border-subtle);
    color: var(--text-primary);
  }
  .agent-kv > div:first-child {
    border-top: 0;
  }
</style>
