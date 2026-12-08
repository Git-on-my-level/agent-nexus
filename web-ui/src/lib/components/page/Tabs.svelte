<script>
  /**
   * The one 36px underline tab bar (Watch, Access, …). Tabs are buttons
   * (`onChange`) or links (`href`); a `count` trails the label, `warn`
   * raises it to the warn tone ("Pending 3").
   * @type {{
   *   tabs: Array<{ id: string, label: string, count?: number | null, warn?: boolean, href?: string, testid?: string }>,
   *   active: string,
   *   onChange?: (id: string) => void,
   *   ariaLabel?: string,
   * }}
   */
  let { tabs, active, onChange, ariaLabel = "Sections" } = $props();

  function onKeydown(event) {
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
    const index = tabs.findIndex((tab) => tab.id === active);
    if (index < 0) return;
    const step = event.key === "ArrowRight" ? 1 : -1;
    const next = tabs[(index + step + tabs.length) % tabs.length];
    if (!next || next.href) return;
    event.preventDefault();
    onChange?.(next.id);
    const bar = /** @type {HTMLElement} */ (event.currentTarget);
    queueMicrotask(() =>
      bar.querySelector(`[data-tab-id="${CSS.escape(next.id)}"]`)?.focus(),
    );
  }
</script>

<!-- svelte-ignore a11y_interactive_supports_focus -->
<div
  class="pg-tabs"
  role="tablist"
  aria-label={ariaLabel}
  onkeydown={onKeydown}
>
  {#each tabs as tab (tab.id)}
    {#if tab.href}
      <a
        class="pg-tab"
        href={tab.href}
        role="tab"
        aria-selected={active === tab.id}
        data-tab-id={tab.id}
        data-testid={tab.testid}
      >
        {tab.label}{#if tab.count != null && tab.count !== 0}<span
            class="pg-tab-count"
            class:is-warn={tab.warn}>{tab.count}</span
          >{/if}
      </a>
    {:else}
      <button
        class="pg-tab"
        type="button"
        role="tab"
        aria-selected={active === tab.id}
        tabindex={active === tab.id ? 0 : -1}
        data-tab-id={tab.id}
        data-testid={tab.testid}
        onclick={() => onChange?.(tab.id)}
      >
        {tab.label}{#if tab.count != null && tab.count !== 0}<span
            class="pg-tab-count"
            class:is-warn={tab.warn}>{tab.count}</span
          >{/if}
      </button>
    {/if}
  {/each}
</div>
