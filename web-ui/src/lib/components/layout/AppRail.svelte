<script>
  import "./appRail.css";
  import Icon from "$lib/components/ui/Icon.svelte";
  import UnsentIndicator from "$lib/components/inbox/UnsentIndicator.svelte";
  import ThemeGlyph from "$lib/components/ui/ThemeGlyph.svelte";
  import { theme } from "$lib/stores/theme.svelte.js";
  import { sharedInboxLink } from "$lib/extensions/shellLinks.js";
  import { tooltip } from "$lib/actions/tooltip.js";

  /**
   * The one left rail, on every workspace page, so moving between Inbox and
   * everything else never swaps chrome. Footer: unsent work, the account
   * row and the Light/Dark toggle.
   *
   * `mode="links"`: the workspace shell, every destination a link.
   * `mode="live"`: the Inbox, whose mailboxes are live buttons passed in as
   * the `primary` snippet. Anything else differs only in what is passed in.
   *
   * Where the deployment has a cross-workspace inbox (`sharedInboxLink`),
   * it is the first rail entry on every page; pass `sharedInbox={null}` on
   * that inbox itself.
   *
   * @type {{
   *   mode?: "links" | "live",
   *   class?: string,
   *   label?: string,
   *   collapsed?: boolean,
   *   nav?: { href: string, label: string, icon: string, active?: boolean, tour?: string, count?: string }[],
   *   identity?: { name: string, initials: string },
   *   accountLabel?: string,
   *   accountOpen?: boolean,
   *   accountId?: string,
   *   unsent?: boolean,
   *   onSearch?: () => void,
   *   onCompose?: () => void,
   *   composeHref?: string,
   *   onAccount?: (event: MouseEvent) => void,
   *   head?: import("svelte").Snippet,
   *   toggle?: import("svelte").Snippet,
   *   primary?: import("svelte").Snippet,
   *   extra?: import("svelte").Snippet,
   *   navCount?: import("svelte").Snippet<[any]>,
   *   accountBadge?: import("svelte").Snippet,
   *   accountMenu?: import("svelte").Snippet,
   *   footNote?: import("svelte").Snippet,
   *   sharedInbox?: { label: string, href: string, icon?: string } | null,
   *   rest?: Record<string, any>,
   * }}
   */
  let {
    mode = "links",
    class: extra_class = "",
    label = "Primary",
    collapsed = false,
    nav = [],
    identity = { name: "You", initials: "Y" },
    accountLabel = "Account menu",
    accountOpen = false,
    accountId = undefined,
    unsent = true,
    onSearch,
    onCompose,
    composeHref = "",
    onAccount,
    head,
    toggle,
    primary,
    extra,
    navCount,
    accountBadge,
    accountMenu,
    footNote,
    sharedInbox = sharedInboxLink(),
    ...rest
  } = $props();

  const dark = $derived(theme.resolved === "dark");
  const themeLabel = $derived(
    `Switch to ${dark ? "light" : "dark"} appearance`,
  );
</script>

<aside
  class="app-rail rail {extra_class}"
  class:is-collapsed={collapsed}
  aria-label={label}
  data-component="AppRail"
  data-rail-mode={mode}
  {...rest}
>
  <div class="app-rail-head">
    {#if head}
      {@render head()}
    {:else}
      <div class="rail-brand">
        <Icon name="brand" /><span translate="no">Nexus</span>
      </div>
    {/if}
    {#if onSearch && !collapsed}
      <button
        class="icon-btn app-rail-search"
        type="button"
        aria-label="Search the workspace"
        title="Search (⌘K)"
        onclick={onSearch}><Icon name="search" /></button
      >
    {/if}
    {@render toggle?.()}
  </div>

  {#if onCompose}
    <button
      class="rail-compose"
      type="button"
      title="New thread"
      onclick={onCompose}
    >
      <Icon name="compose" /><span class="rail-item-label">New thread</span>
    </button>
  {:else if composeHref}
    <a class="rail-compose" href={composeHref} title="New thread">
      <Icon name="compose" /><span class="rail-item-label">New thread</span>
    </a>
  {/if}
  {#if collapsed && onSearch}
    <button
      class="rail-item app-rail-search-item"
      type="button"
      aria-label="Search the workspace"
      title="Search (⌘K)"
      onclick={onSearch}><Icon name="search" /></button
    >
  {/if}

  <nav class="rail-scroll" aria-label={mode === "live" ? "Mailboxes" : label}>
    {#if sharedInbox}
      <div class="rail-group">
        <a
          class="rail-item rail-shared-inbox"
          href={sharedInbox.href}
          aria-label={sharedInbox.label}
          title={collapsed ? sharedInbox.label : undefined}
          data-shared-inbox-link="rail"
        >
          <Icon name={sharedInbox.icon || "inbox"} />
          <span class="rail-item-label">{sharedInbox.label}</span>
          <span class="rail-count"><Icon name="arrowR" /></span>
        </a>
      </div>
    {/if}
    {@render primary?.()}
    {#if nav.length}
      <div class="rail-group">
        {#each nav as item (item.href)}
          <a
            class="rail-item"
            class:is-active={item.active}
            href={item.href}
            aria-current={item.active ? "page" : undefined}
            aria-label={item.label}
            title={collapsed ? item.label : undefined}
            data-tour={item.tour}
            data-sveltekit-preload-data="hover"
          >
            <Icon name={item.icon} />
            <span class="rail-item-label">{item.label}</span>
            {#if navCount}<span class="rail-count"
                >{@render navCount(item)}</span
              >{/if}
          </a>
        {/each}
      </div>
    {/if}
    {@render extra?.()}
  </nav>

  <div class="rail-foot">
    {@render footNote?.()}
    {#if unsent}<UnsentIndicator {collapsed} />{/if}
    <div class="rail-foot-row" id={accountId}>
      {@render accountMenu?.()}
      <button
        class="rail-item app-rail-account"
        type="button"
        aria-haspopup="menu"
        aria-expanded={accountOpen}
        aria-label={accountLabel}
        title={collapsed ? identity.name : undefined}
        onclick={onAccount}
      >
        {#if identity.name}
          <span class="avatar is-me" aria-hidden="true"
            >{identity.initials}</span
          >
          <span
            class="rail-item-label"
            translate="no"
            use:tooltip={{ text: identity.name, ifClipped: true }}
            >{identity.name}</span
          >
        {:else}
          <!-- The account is still loading: a quiet placeholder, not a
               stand-in name that flips to the real one. -->
          <span class="avatar is-me is-pending" aria-hidden="true"></span>
          <span class="rail-item-label rail-identity-pending" aria-hidden="true"
          ></span>
        {/if}
        {@render accountBadge?.()}
        <span class="rail-count"><Icon name="chevU" /></span>
      </button>
      {#if !collapsed}
        <button
          class="icon-btn"
          type="button"
          aria-label={themeLabel}
          title={themeLabel}
          onclick={() => theme.toggle()}
        >
          <ThemeGlyph />
        </button>
      {/if}
    </div>
  </div>
</aside>
