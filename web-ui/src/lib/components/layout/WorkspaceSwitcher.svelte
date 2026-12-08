<script>
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * The rail head: the current workspace, and a switcher when there is more
   * than one. A failed workspace stays listed but cannot be picked.
   *
   * @type {{
   *   workspaces?: any[],
   *   current: { label?: string, slug?: string, organizationSlug?: string } | null,
   *   open?: boolean,
   *   onToggle: () => void,
   *   onPick: (workspace: any) => void,
   *   onPreload?: (workspace: any) => void,
   * }}
   */
  let {
    workspaces = [],
    current,
    open = false,
    onToggle,
    onPick,
    onPreload = () => {},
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

<div class="app-rail-ws" id="workspace-picker-container">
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
      <div
        class="app-menu app-rail-ws-menu"
        role="listbox"
        aria-label="Switch workspace"
      >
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
            <span class="app-menu-item-text" translate="no"
              >{ws.label || ws.slug || "(unknown)"}{#if ws._loadFailed}
                <span class="app-menu-sub">(failed to load)</span>{/if}</span
            >
            {#if on}<Icon name="check" />{/if}
          </button>
        {/each}
      </div>
    {/if}
  {:else}
    <div class="app-rail-ws-trigger" title={label}>
      <span class="app-rail-ws-mark" aria-hidden="true">{mark(label)}</span>
      <span class="rail-item-label" translate="no">{label}</span>
    </div>
  {/if}
</div>
