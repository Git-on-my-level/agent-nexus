<script>
  import { page } from "$app/stores";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { settingsSubnavGroups } from "$lib/navigation.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";

  /**
   * The Settings layout: a quiet left sub-nav (same item style as the app
   * rail) and a 640px content column. Pages render their own PageHeader and
   * grouped lists (`.pg-group`) inside. The sub-nav hides below 900px,
   * where the phone More hub is the index.
   * @type {{ children?: import("svelte").Snippet }}
   */
  let { children } = $props();

  const href = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  const current = $derived.by(() => {
    const path = $page.url.pathname;
    let best = "";
    for (const group of settingsSubnavGroups) {
      for (const item of group.items) {
        if (path.endsWith(item.href) || path.includes(`${item.href}/`)) {
          if (item.href.length > best.length) best = item.href;
        }
      }
    }
    return best;
  });
</script>

<div class="pg-settings" data-component="SettingsLayout">
  <nav class="pg-settings-nav" aria-label="Settings">
    {#each settingsSubnavGroups as group (group.label)}
      <p class="pg-settings-nav-label">{group.label}</p>
      {#each group.items as item (item.href)}
        <a
          class="pg-settings-nav-item"
          href={href(item.href)}
          aria-current={current === item.href ? "page" : undefined}
        >
          <Icon name={item.railIcon} />
          <span>{item.label}</span>
        </a>
      {/each}
    {/each}
  </nav>
  <div class="pg-settings-main">{@render children?.()}</div>
</div>
