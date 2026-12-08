<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import AccessNavCount from "$lib/components/access/AccessNavCount.svelte";
  import { accountMenuGroups } from "$lib/navigation";
  import { shellLinks } from "$lib/extensions/shellLinks.js";
  import { theme } from "$lib/stores/theme.svelte.js";

  /**
   * The account menu in the rail footer: who you are and where, the
   * workspace's settings and diagnostics, links a wrapping deployment adds
   * (`$lib/extensions/shellLinks.js`), appearance, fixture personas in dev,
   * and sign out last.
   *
   * @type {{
   *   identity: { primaryLabel: string, secondaryLabel?: string },
   *   workspaceLabel?: string,
   *   organizationSlug?: string,
   *   workspaceSlug?: string,
   *   href: (path: string) => string,
   *   isActive: (path: string) => boolean,
   *   accessBadgeEnabled?: boolean,
   *   hostedAccountPath?: string,
   *   signedIn?: boolean,
   *   personas?: { persona_id: string, display_label: string }[],
   *   personaBusy?: boolean,
   *   onPersona?: (id: string) => void,
   *   onShortcuts?: () => void,
   *   onSignOut: () => void,
   *   onClose: () => void,
   * }}
   */
  let {
    identity,
    workspaceLabel = "",
    organizationSlug = "",
    workspaceSlug = "",
    href,
    isActive,
    accessBadgeEnabled = false,
    hostedAccountPath = "",
    signedIn = false,
    personas = [],
    personaBusy = false,
    onPersona,
    onShortcuts,
    onSignOut,
    onClose,
  } = $props();

  let personaOpen = $state(false);
  const extraLinks = $derived(shellLinks({ organizationSlug, workspaceSlug }));
  const sub = $derived(
    [identity.secondaryLabel, workspaceLabel].filter(Boolean).join(" · "),
  );
  const groups = $derived(
    accountMenuGroups.map((group) =>
      group.label === "Settings"
        ? {
            ...group,
            items: [
              ...group.items,
              {
                label: "Ask preferences",
                href: "/decide/preferences",
                railIcon: "sliders",
              },
            ],
          }
        : group,
    ),
  );
</script>

<div class="app-menu" role="menu" aria-label="Account">
  <div class="app-menu-head">
    <p class="app-menu-name" title={identity.primaryLabel}>
      {identity.primaryLabel}
    </p>
    {#if sub}<p class="app-menu-sub" title={sub}>{sub}</p>{/if}
  </div>

  {#each groups as group, groupIndex (group.label)}
    <div class="app-menu-sep"></div>
    <div
      role="group"
      aria-labelledby={`shell-account-group-${groupIndex}`}
      data-account-group={group.label}
    >
      <p class="app-menu-label" id={`shell-account-group-${groupIndex}`}>
        {group.label}
      </p>
      {#each group.items as item (item.href)}
        <a
          class="app-menu-item"
          class:is-active={isActive(item.href)}
          href={href(item.href)}
          role="menuitem"
          data-tour={item.href === "/access" ? "access" : undefined}
          onclick={onClose}
        >
          <Icon name={item.railIcon} />
          <span class="app-menu-item-text">{item.label}</span>
          {#if item.count === "access-pending"}
            <AccessNavCount
              workspace={workspaceSlug}
              enabled={accessBadgeEnabled}
            />
          {/if}
        </a>
      {/each}
    </div>
  {/each}

  {#if extraLinks.length}
    <div class="app-menu-sep"></div>
    {#each extraLinks as link (link.href)}
      <a
        class="app-menu-item"
        href={link.href}
        role="menuitem"
        onclick={onClose}
      >
        <Icon name={link.icon || "arrowR"} />
        <span class="app-menu-item-text">{link.label}</span>
      </a>
    {/each}
  {/if}

  <div class="app-menu-sep"></div>
  <button
    class="app-menu-item"
    type="button"
    role="menuitem"
    onclick={() => theme.toggle()}
  >
    <Icon name={theme.resolved === "dark" ? "sun" : "moon"} />
    <span class="app-menu-item-text"
      >{theme.resolved === "dark"
        ? "Light appearance"
        : "Dark appearance"}</span
    >
  </button>
  {#if onShortcuts}
    <button
      class="app-menu-item"
      type="button"
      role="menuitem"
      onclick={() => {
        onClose();
        onShortcuts();
      }}
    >
      <Icon name="keyboard" />
      <span class="app-menu-item-text">Keyboard shortcuts</span>
    </button>
  {/if}

  {#if personas.length && onPersona}
    <!-- A disclosure, not a menu item: it opens the persona list in place. -->
    <button
      class="app-menu-item"
      type="button"
      aria-expanded={personaOpen}
      disabled={personaBusy}
      onclick={() => (personaOpen = !personaOpen)}
    >
      <Icon name="persona" />
      <span class="app-menu-item-text">Switch fixture persona</span>
      <Icon name={personaOpen ? "chevU" : "chevD"} />
    </button>
    {#if personaOpen}
      {#each personas as persona (persona.persona_id)}
        <button
          class="app-menu-item"
          type="button"
          role="menuitem"
          disabled={personaBusy}
          onclick={() => {
            onClose();
            onPersona(persona.persona_id);
          }}
        >
          <span class="app-menu-item-text" style="padding-left: 25px"
            >{persona.display_label}</span
          >
        </button>
      {/each}
    {/if}
  {/if}

  <div class="app-menu-sep"></div>
  {#if hostedAccountPath}
    <a
      class="app-menu-item"
      href={hostedAccountPath}
      role="menuitem"
      onclick={onClose}
    >
      <Icon name="user" /><span class="app-menu-item-text">Account</span>
    </a>
  {/if}
  <button
    class="app-menu-item is-danger"
    type="button"
    role="menuitem"
    onclick={() => {
      onClose();
      onSignOut();
    }}
  >
    <Icon name="signOut" />
    <span class="app-menu-item-text"
      >{signedIn ? "Sign out" : "Switch identity"}</span
    >
  </button>
</div>
