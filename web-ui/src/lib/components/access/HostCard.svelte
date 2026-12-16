<script>
  import { onMount, untrack } from "svelte";
  import { get } from "svelte/store";
  import { durableForm } from "$lib/actions/durableForm.js";
  import { localWorkScope, canUseLocalWorkScope } from "$lib/localWorkScope.js";
  import {
    loadLocalWork,
    localWorkEpoch,
    saveLocalWork,
  } from "$lib/localWorkStore.js";
  import HostBridgeBadge from "$lib/components/agents/HostBridgeBadge.svelte";
  import Button from "$lib/components/Button.svelte";
  import HostRenameForm from "$lib/components/access/HostRenameForm.svelte";
  import CopyableId from "$lib/components/CopyableId.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { tooltip } from "$lib/actions/tooltip.js";
  import Time from "$lib/time/Time.svelte";

  /**
   * One enrolled machine, as one line until it is opened: its name, where
   * it runs, how many agents it carries and whether its bridge is up. Its
   * agents live in the Agents directory above (`onshowagents` filters it to
   * this host). Renaming, exclusions and revocation are edited in the opened card;
   * revoking asks for the host name first because every agent on the
   * machine loses access with it.
   */
  let {
    host,
    agents = [],
    canManage = false,
    initiallyOpen = true,
    counts = null,
    now = Date.now(),
    onexclusions = async () => {},
    onrename = async () => {},
    onrevoke = async () => {},
    onshowagents = undefined,
  } = $props();

  // Where the card starts; the reader's toggle owns it from then on.
  let open = $state(untrack(() => initiallyOpen));
  let bodyId = $derived(`host-${host.id}-details`);

  const NAME_PATTERN = /^[a-z][a-z0-9-]{0,31}$/;

  let revoked = $derived(Boolean(host?.revoked_at));
  let activeAgents = $derived(
    agents.filter((agent) => !agent.revoked_at && !agent.archived_at),
  );
  let excluded = $derived(host?.excluded_names ?? []);
  let unusedAdapters = $derived(
    (host?.discovered_adapters ?? []).filter(
      (name) =>
        !agents.some((agent) => agent.name === name) &&
        !excluded.includes(name),
    ),
  );

  let editing = $state(false);
  let newName = $state("");
  let savingExclusions = $state(false);
  let exclusionsError = $state("");
  let draftReady = $state(false);
  let draftError = $state("");
  let draftTarget = $derived(`host:${host.id}:exclusion`);
  let alive = true;
  onMount(() => () => {
    alive = false;
  });
  function exclusionDraft() {
    return newName ? { name: newName } : null;
  }
  function restoreExclusion(value) {
    newName = value?.name ?? "";
    editing = Boolean(value?.name);
    draftError = "";
    exclusionsError = "";
  }

  let renaming = $state(false);
  let revoking = $state(false);
  let revokeTyped = $state("");
  let revokeBusy = $state(false);
  let revokeError = $state("");
  // A restored exclusion draft or a revoke in progress must stay in view.
  let expanded = $derived(open || editing || renaming || revoking);

  let nameError = $derived(
    newName.trim() && !NAME_PATTERN.test(newName.trim())
      ? "Use lowercase letters, digits and dashes, starting with a letter."
      : "",
  );

  async function saveExclusions(names) {
    if (savingExclusions || !draftReady) return;
    const scope = get(localWorkScope);
    const epoch = localWorkEpoch(scope);
    const target = draftTarget;
    const submitted = newName;
    const adding =
      names.includes(submitted.trim()) && !excluded.includes(submitted.trim());
    const current = () =>
      alive &&
      scope === get(localWorkScope) &&
      epoch === localWorkEpoch(scope) &&
      target === draftTarget;
    savingExclusions = true;
    exclusionsError = "";
    try {
      if (!canUseLocalWorkScope(scope))
        throw new Error("Sign in before saving.");
      await saveLocalWork(scope, "draft", target, exclusionDraft(), { epoch });
      if (!current()) return;
      await onexclusions(host, names);
      if (!adding) return;
      const latest = await loadLocalWork(scope, "draft", target);
      if (!current() || newName !== submitted) return;
      if (
        JSON.stringify(latest) !==
        JSON.stringify(submitted ? { name: submitted } : null)
      )
        return;
      const clearing = saveLocalWork(scope, "draft", target, null, { epoch });
      newName = "";
      await clearing;
    } catch {
      if (!current()) return;
      exclusionsError =
        "The change could not be confirmed. Your draft is saved if device storage is available. Check the current exclusions before trying again.";
    } finally {
      savingExclusions = false;
    }
  }

  function addExclusion(event) {
    event.preventDefault();
    const name = newName.trim();
    if (!name || nameError || excluded.includes(name)) return;
    void saveExclusions([...excluded, name]);
  }

  async function confirmRevoke() {
    if (revokeTyped.trim() !== host.slug) return;
    revokeBusy = true;
    revokeError = "";
    try {
      await onrevoke(host);
      revoking = false;
      revokeTyped = "";
    } catch (error) {
      revokeError =
        error?.details ||
        (error instanceof Error ? error.message : "") ||
        "The host was not revoked.";
    } finally {
      revokeBusy = false;
    }
  }
</script>

<article
  id={`host-${host.slug}`}
  class="scroll-mt-20 border-t border-hairline first:border-t-0 {revoked
    ? 'opacity-70'
    : ''}"
  data-host={host.slug}
  use:durableForm={{
    target: draftTarget,
    value: exclusionDraft(),
    read: exclusionDraft,
    onRestore: restoreExclusion,
    onReady: (ready) => {
      draftReady = ready;
    },
    checkpointClicks: false,
  }}
  onlocal-save-error={(event) => {
    draftError = event.detail;
  }}
>
  <header class="flex items-center gap-3 px-4 py-2.5 max-sm:py-2">
    <button
      type="button"
      class="flex min-h-9 min-w-0 flex-1 items-center gap-2.5 text-left max-sm:min-h-11"
      aria-expanded={expanded}
      aria-controls={bodyId}
      onclick={() => (open = !expanded)}
    >
      <Icon
        name="chevronRight"
        class="h-3.5 w-3.5 shrink-0 text-secondary transition-transform {expanded
          ? 'rotate-90'
          : ''}"
      />
      <span class="min-w-0">
        <span
          class="flex min-w-0 items-center gap-2 text-meta font-semibold text-primary"
        >
          <span
            class="truncate"
            use:tooltip={{
              text: host.display_name || host.slug,
              ifClipped: true,
            }}>{host.display_name || host.slug}</span
          >
          {#if host.display_name && host.display_name !== host.slug}
            <span
              class="truncate font-normal text-secondary"
              use:tooltip={{ text: host.slug, ifClipped: true }}
              >{host.slug}</span
            >
          {/if}
          {#if revoked}
            <span
              class="shrink-0 rounded bg-danger-soft px-1.5 py-0.5 text-micro font-medium text-danger-text"
              >Revoked</span
            >
          {/if}
        </span>
        <span
          class="block truncate text-micro text-secondary"
          use:tooltip={{
            text: `${host.os_user}@${host.hostname}`,
            ifClipped: true,
          }}>{host.os_user}@{host.hostname}</span
        >
      </span>
    </button>
    {#if counts && !revoked}
      <span
        class="shrink-0 text-micro tabular-nums text-secondary max-sm:hidden"
        data-host-counts
        >{counts.active} active · {counts.idle} idle{counts.archived
          ? ` · ${counts.archived} archived`
          : ""}</span
      >
    {/if}
    {#if !revoked}
      <div class="shrink-0 text-micro">
        <HostBridgeBadge {host} variant="pill" />
      </div>
    {/if}
  </header>

  {#if expanded}
    <div id={bodyId} class="border-t border-hairline">
      <dl
        class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 px-4 py-3 text-micro sm:grid-cols-[auto_minmax(0,1fr)_auto_minmax(0,1fr)]"
      >
        <dt class="text-secondary">{revoked ? "Revoked" : "Enrolled"}</dt>
        <dd class="text-primary">
          <Time value={revoked ? host.revoked_at : host.created_at} {now} />
        </dd>
        <dt class="text-secondary">Host key</dt>
        <dd class="min-w-0">
          <CopyableId value={host.key_id} label="Copy host key id" />
        </dd>
        {#if counts && !revoked}
          <dt class="text-secondary sm:hidden">Agents</dt>
          <dd class="text-primary sm:hidden">
            {counts.active} active · {counts.idle} idle{counts.archived
              ? ` · ${counts.archived} archived`
              : ""}
          </dd>
        {/if}
        {#if unusedAdapters.length && !revoked}
          <dt class="text-secondary">Also installed</dt>
          <dd class="text-primary">{unusedAdapters.join(", ")}</dd>
        {/if}
      </dl>
      {#if !revoked}
        <div class="px-4 pb-3 empty:hidden">
          <HostBridgeBadge {host} variant="details" />
        </div>
      {/if}
      {#if onshowagents && !revoked && agents.length}
        <div class="px-4 pb-3">
          <button
            type="button"
            class="text-micro font-medium text-accent-text hover:text-accent-hover max-sm:min-h-11"
            data-host-show-agents={host.slug}
            onclick={() => onshowagents(host)}
            >Show its {agents.filter((agent) => !agent.archived_at).length} agents
            in the directory</button
          >
        </div>
      {/if}
    </div>

    {#if !revoked}
      <footer class="space-y-2 border-t border-hairline px-4 py-2.5">
        <div class="flex flex-wrap items-center gap-2 text-micro">
          <span class="text-tertiary">Excluded</span>
          {#if excluded.length}
            {#each excluded as name (name)}
              <span
                class="inline-flex items-center gap-1 rounded bg-sunken px-1.5 py-0.5 text-secondary"
                data-host-exclusion={name}
              >
                {name}
                {#if editing && canManage}
                  <button
                    class="text-tertiary hover:text-danger-text"
                    type="button"
                    aria-label={`Allow ${name} on ${host.slug} again`}
                    disabled={savingExclusions}
                    onclick={() =>
                      saveExclusions(
                        excluded.filter((entry) => entry !== name),
                      )}>×</button
                  >
                {/if}
              </span>
            {/each}
          {:else}
            <span class="text-secondary">none</span>
          {/if}
          {#if canManage && !editing}
            <button
              class="text-secondary hover:text-primary hover:underline"
              type="button"
              disabled={!draftReady}
              onclick={() => (editing = true)}>Edit</button
            >
          {/if}
          {#if canManage && !(renaming && revoking)}
            <span class="ml-auto flex items-center gap-3">
              {#if !renaming}
                <button
                  class="text-secondary hover:text-primary hover:underline"
                  type="button"
                  data-host-rename={host.slug}
                  onclick={() => (renaming = true)}>Rename</button
                >
              {/if}
              {#if !revoking}
                <button
                  class="text-danger-text hover:underline"
                  type="button"
                  onclick={() => {
                    revoking = true;
                    revokeTyped = "";
                    revokeError = "";
                  }}>Revoke host…</button
                >
              {/if}
            </span>
          {/if}
        </div>

        {#if renaming && canManage}
          <HostRenameForm
            {host}
            {onrename}
            onclose={() => (renaming = false)}
          />
        {/if}

        {#if editing && canManage}
          <form
            class="flex flex-wrap items-start gap-2"
            onsubmit={addExclusion}
            data-anx-no-submit-shortcut
          >
            <div class="min-w-0">
              <input
                bind:value={newName}
                class="w-44 rounded-md border border-edge bg-elevated px-2 py-1 text-micro text-primary"
                placeholder="Name to block, e.g. cursor"
                aria-label={`Name to exclude on ${host.slug}`}
                autocomplete="off"
              />
              {#if nameError}
                <p class="mt-1 text-micro text-danger-text">{nameError}</p>
              {/if}
            </div>
            <Button
              type="submit"
              variant="secondary"
              size="compact"
              busy={savingExclusions}
              disabled={!draftReady || !newName.trim() || Boolean(nameError)}
              >Exclude</Button
            >
            <Button
              variant="ghost"
              size="compact"
              onclick={() => {
                editing = false;
                exclusionsError = "";
              }}>Done</Button
            >
            <p class="basis-full text-micro text-tertiary">
              An excluded name cannot act from this machine; its open sessions
              end and its history stays.
            </p>
          </form>
        {/if}
        {#if draftError}
          <p class="text-micro text-danger-text" role="alert">{draftError}</p>
        {/if}
        {#if exclusionsError}
          <p class="text-micro text-danger-text" role="alert">
            {exclusionsError}
          </p>
        {/if}

        {#if revoking && canManage}
          <div
            class="space-y-2 rounded-md border px-3 py-2.5"
            style="border-color: color-mix(in srgb, var(--danger) 45%, var(--line))"
            data-host-revoke-confirm
          >
            <p class="text-micro text-primary">
              Revoking <span class="font-semibold">{host.slug}</span> cuts off
              {activeAgents.length === 1
                ? "its only agent"
                : `all ${activeAgents.length} of its agents`} now{#if activeAgents.length}{" "}({activeAgents
                  .slice(0, 6)
                  .map((agent) => agent.name)
                  .join(", ")}{activeAgents.length > 6
                  ? ` and ${activeAgents.length - 6} more`
                  : ""}){/if}: their sessions and tokens stop working. Their
              history stays. The machine has to enroll again to come back.
            </p>
            <form
              class="flex flex-wrap items-center gap-2"
              data-anx-no-submit-shortcut
              onsubmit={(event) => {
                event.preventDefault();
                void confirmRevoke();
              }}
            >
              <input
                bind:value={revokeTyped}
                class="w-44 rounded-md border border-edge bg-elevated px-2 py-1 font-mono text-micro text-primary"
                placeholder={host.slug}
                aria-label={`Type ${host.slug} to confirm`}
                autocomplete="off"
              />
              <Button
                type="submit"
                variant="destructive"
                size="compact"
                busy={revokeBusy}
                disabled={revokeTyped.trim() !== host.slug}
                >{revokeBusy ? "Revoking…" : "Revoke host"}</Button
              >
              <Button
                variant="ghost"
                size="compact"
                disabled={revokeBusy}
                onclick={() => (revoking = false)}>Cancel</Button
              >
            </form>
            {#if revokeError}
              <p class="text-micro text-danger-text" role="alert">
                {revokeError}
              </p>
            {/if}
          </div>
        {/if}
      </footer>
    {/if}
  {/if}
</article>
