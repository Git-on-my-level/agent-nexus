<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { sharedInboxLink } from "$lib/extensions/shellLinks.js";
  import { tooltip } from "$lib/actions/tooltip.js";

  /**
   * The rail head: the current workspace, and a switcher when there is more
   * than one. A failed workspace stays listed but cannot be picked. Where
   * the deployment has a cross-workspace inbox (`sharedInboxLink`), it leads
   * the menu, above the workspaces.
   *
   * @type {{
   *   workspaces?: any[],
   *   current: { label?: string, slug?: string, organizationSlug?: string } | null,
   *   open?: boolean,
   *   onToggle: () => void,
   *   onPick: (workspace: any) => void,
   *   onPreload?: (workspace: any) => void,
   *   sharedInbox?: { label: string, href: string, icon?: string } | null,
   *   id?: string,
   * }}
   */
  let {
    workspaces = [],
    current,
    open = false,
    onToggle,
    onPick,
    onPreload = () => {},
    id = "workspace-picker-container",
    sharedInbox = sharedInboxLink({
      organizationSlug: current?.organizationSlug,
      workspaceSlug: current?.slug,
    }),
  } = $props();

  const multiple = $derived(workspaces.length > 1);
  const label = $derived(current?.label || current?.slug || "Workspace");

  function mark(text) {
    return (text || "?")
      .split(/[\s-]+/)
      .map((w) => w[0])
      .join("")
      .slice(0, 2)
      .toUpperCase();
  }

  const isCurrent = (ws) =>
    ws.slug === current?.slug &&
    ws.organizationSlug === current?.organizationSlug;
</script>

<div class="app-rail-ws" {id}>
  {#if multiple}
    <button
      class="app-rail-ws-trigger"
      type="button"
      aria-expanded={open}
      aria-haspopup="listbox"
      title={label}
      onclick={onToggle}
    >
      <span class="app-rail-ws-mark" aria-hidden="true">{mark(label)}</span>
      <span class="rail-item-label" translate="no">{label}</span>
      <Icon name={open ? "chevU" : "chevD"} />
    </button>
    {#if open}
      <div class="app-menu app-rail-ws-menu">
        {#if sharedInbox}
          <a
            class="app-menu-item"
            href={sharedInbox.href}
            onclick={onToggle}
            data-shared-inbox-link="menu"
          >
            <Icon name={sharedInbox.icon || "inbox"} />
            <span class="app-menu-item-text">{sharedInbox.label}</span>
          </a>
          <div class="app-menu-sep" role="presentation"></div>
        {/if}
        <div role="listbox" aria-label="Switch workspace">
          {#each workspaces as ws (`${ws.organizationSlug}/${ws.slug}`)}
            {@const on = isCurrent(ws)}
            <button
              class="app-menu-item"
              class:is-active={on}
              type="button"
              role="option"
              aria-selected={on}
              disabled={ws._loadFailed}
              onclick={() => !ws._loadFailed && onPick(ws)}
              onpointerenter={() => onPreload(ws)}
              onfocus={() => onPreload(ws)}
            >
              <span class="app-rail-ws-mark" aria-hidden="true"
                >{mark(ws.label)}</span
              >
              <span
                class="app-menu-item-text"
                translate="no"
                use:tooltip={{
                  text: ws.label || ws.slug || "(unknown)",
                  ifClipped: true,
                }}
                >{ws.label || ws.slug || "(unknown)"}{#if ws._loadFailed}
                  <span class="app-menu-sub">(failed to load)</span>{/if}</span
              >
              {#if on}<Icon name="check" />{/if}
            </button>
          {/each}
        </div>
      </div>
    {/if}
  {:else}
    <div class="app-rail-ws-trigger" title={label}>
      <span class="app-rail-ws-mark" aria-hidden="true">{mark(label)}</span>
      <span class="rail-item-label" translate="no">{label}</span>
    </div>
  {/if}
</div>
