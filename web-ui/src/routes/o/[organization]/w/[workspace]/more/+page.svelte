<script>
  import { browser } from "$app/environment";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { get } from "svelte/store";

  import {
    actorRegistry,
    clearSelectedActor,
    lookupActorDisplayName,
    principalRegistry,
    selectedActorId,
  } from "$lib/actorSession";
  import {
    authenticatedAgent,
    isHumanWorkspacePrincipal,
    logoutAuthSession,
  } from "$lib/authSession";
  import {
    hostedSession,
    loadHostedSession,
  } from "$lib/extensions/accountSession.js";
  import Icon from "$lib/components/ui/Icon.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import AccessNavCount from "$lib/components/access/AccessNavCount.svelte";
  import { ACCOUNT_MENU_ICONS, settingsNavGroups } from "$lib/navigation";
  import { bindWorkspaceHref, workspacePath } from "$lib/workspacePaths";
  import { computeWorkspaceShellIdentity } from "$lib/workspaceShellIdentity.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  let organizationSlug = $derived($page.params.organization);
  let workspaceSlug = $derived($page.params.workspace);
  let workspaces = $derived($page.data?.workspaces ?? []);
  let hasMultipleWorkspaces = $derived(workspaces.length > 1);
  let hostedMode = $derived($page.data?.shellCapabilities?.mode === "hosted");
  let hostedAccountPath = $derived(
    String($page.data?.shellCapabilities?.accountPath ?? "").trim() || "/",
  );

  let workspaceHref = $derived(
    bindWorkspaceHref(organizationSlug, workspaceSlug),
  );

  // The person's name, as the sidebar shows it. The principal handle
  // (`passkey.maya.chen.…`) is a machine identifier; it is only copyable.
  let actorId = $derived(
    $authenticatedAgent?.actor_id || $selectedActorId || "",
  );
  let selectedActorName = $derived.by(() => {
    const resolvedName = lookupActorDisplayName(
      actorId,
      $actorRegistry,
      $principalRegistry,
    );
    const unresolved =
      !resolvedName ||
      resolvedName === actorId ||
      resolvedName === "Unknown actor";
    if (unresolved && $authenticatedAgent?.username)
      return $authenticatedAgent.username;
    return resolvedName || "Unknown identity";
  });

  let hostedSessionSnap = $state(get(hostedSession));
  $effect(() => {
    const unsub = hostedSession.subscribe((value) => {
      hostedSessionSnap = value;
    });
    return () => unsub();
  });

  $effect(() => {
    if (!browser || !hostedMode) {
      return;
    }
    void loadHostedSession();
  });

  let shellIdentity = $derived(
    computeWorkspaceShellIdentity({
      hostedMode,
      hostedAccount: hostedSessionSnap.account,
      selectedActorName,
      authenticatedAgent: $authenticatedAgent,
    }),
  );
  let initials = $derived(shellIdentity.initials);

  function workspaceInitials(label) {
    return (label || "?")
      .split(/[\s-]+/)
      .map((w) => w[0])
      .join("")
      .slice(0, 2)
      .toUpperCase();
  }

  async function switchIdentity() {
    if (!workspaceSlug) return;
    if ($authenticatedAgent) {
      await logoutAuthSession({ workspaceSlug, clearActor: true });
      window.location.assign(workspaceHref("/login"));
      return;
    }
    if (browser) clearSelectedActor(localStorage, workspaceSlug);
  }

  async function switchWorkspace(slug) {
    if (!slug || slug === workspaceSlug) return;
    const entry = workspaces.find((w) => w.slug === slug);
    const org = entry?.organizationSlug ?? organizationSlug;
    await goto(workspacePath(org, slug, "/"));
  }

  // Rail icons (Icon.svelte names) for every hub destination.
  const HUB_ICONS = {
    ...ACCOUNT_MENU_ICONS,
    "/initiatives": "layers",
    "/docs": "doc",
    "/agents": "agents",
  };

  usePageTitle(() => "Settings · Agent Nexus");
</script>

<div class="more-hub">
  <PageHeader title="Settings" />
  <!-- Secondary navigation, grouped: Workspace, Settings, then Diagnostics.
       The group label is rendered from the data so a new group cannot
       silently land under the wrong heading. -->
  {#each settingsNavGroups as group (group.label)}
    <section>
      <h2 class="pg-group-title">{group.label}</h2>
      <div class="pg-group">
        {#each group.items as item (item.href)}
          <a
            class="pg-group-row"
            href={workspaceHref(item.href)}
            data-tour={item.href === "/access" ? "access" : undefined}
          >
            <Icon name={HUB_ICONS[item.href] ?? "settings"} />
            <span class="pg-group-label">{item.label}</span>
            <span class="pg-group-control">
              {#if item.count === "access-pending"}
                <AccessNavCount
                  workspace={workspaceSlug}
                  enabled={isHumanWorkspacePrincipal($authenticatedAgent)}
                />
              {/if}
              {#if item.hint}
                <span class="hidden sm:inline">{item.hint}</span>
              {/if}
              <Icon name="chevR" />
            </span>
          </a>
        {/each}
      </div>
    </section>
  {/each}

  {#if hostedMode}
    <section>
      <h2 class="pg-group-title">Account</h2>
      <div class="pg-group">
        <a class="pg-group-row" href={hostedAccountPath}>
          <Icon name="user" />
          <span class="pg-group-label">Account</span>
          <span class="pg-group-control">
            <span class="hidden sm:inline"
              >{$page.data?.shellCapabilities?.accountDescription ||
                "Account and workspaces"}</span
            >
            <Icon name="chevR" />
          </span>
        </a>
      </div>
    </section>
  {/if}

  <!-- Workspace switcher (multi-workspace only) -->
  {#if hasMultipleWorkspaces}
    <section>
      <h2 class="pg-group-title">Switch workspace</h2>
      <div class="pg-group">
        {#each workspaces as ws (ws.slug)}
          {@const isCurrent = ws.slug === workspaceSlug}
          <button
            class="pg-group-row"
            class:is-current={isCurrent}
            onclick={() => switchWorkspace(ws.slug)}
            type="button"
          >
            <span class="ws-mark" aria-hidden="true">
              {workspaceInitials(ws.label)}
            </span>
            <span class="pg-group-label truncate">{ws.label}</span>
            {#if isCurrent}
              <span class="pg-group-control current-check"
                ><Icon name="check" label="Current workspace" /></span
              >
            {/if}
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <!-- Identity -->
  <section>
    <h2 class="pg-group-title">Identity</h2>
    <div class="pg-group">
      <div class="pg-group-row">
        <span class="identity-mark" aria-hidden="true">{initials}</span>
        <span class="pg-group-label">
          <span class="block truncate font-medium"
            >{shellIdentity.primaryLabel}</span
          >
          <small>{$authenticatedAgent ? "Signed in" : "Dev actor mode"}</small>
        </span>
        {#if actorId}
          <span class="pg-group-control">
            <CopyButton
              value={actorId.startsWith("actor:")
                ? actorId
                : `actor:${actorId}`}
              label="Copy actor id"
              title="Copy your actor id for the CLI"
              iconOnly
            />
          </span>
        {/if}
      </div>
      <button class="pg-group-row" onclick={switchIdentity} type="button">
        <Icon name="signOut" />
        <span class="pg-group-label"
          >{$authenticatedAgent ? "Sign out" : "Switch identity"}</span
        >
      </button>
    </div>
  </section>
</div>

<style>
  .more-hub {
    max-width: 640px;
  }
  .current-check {
    color: var(--accent);
  }
  .pg-group-row.is-current {
    font-weight: var(--weight-medium);
  }
  .ws-mark,
  .identity-mark {
    display: inline-grid;
    place-items: center;
    flex: none;
    width: 24px;
    height: 24px;
    border-radius: var(--radius-xs);
    background: var(--bg-sunken);
    color: var(--text-secondary);
    font-size: 11px;
    font-weight: var(--weight-semibold);
  }
  .identity-mark {
    width: 28px;
    height: 28px;
    border-radius: 50%;
  }
</style>
