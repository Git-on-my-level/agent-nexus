<script>
  import { tick } from "svelte";

  /**
   * Watch's tab row in the shared 36px underline grammar (`.pg-tabs`, as
   * on Access): Initiatives, Loops, Trends, then pinned and opened
   * dashboards. Tabs carry a pinned glyph and a "need you" count, and the
   * "More dashboards" picker sits at the row's end (`trailing`).
   *
   * Tabs that do not fit scroll sideways with no visible scrollbar; a tab
   * picked off-screen (a dashboard from the menu, a link to Loops on a
   * phone) scrolls into view.
   *
   * @type {{
   *   tabs: Array<{ key: string, label: string, active: boolean, select: () => void, pinned?: boolean, badge?: number }>,
   *   trailing?: import("svelte").Snippet,
   * }}
   */
  let { tabs, trailing } = $props();

  let tabList = $state(null);
  let activeTabKey = $derived(tabs.find((t) => t.active)?.key ?? "");
  $effect(() => {
    if (!activeTabKey || !tabList) return;
    const list = tabList;
    // Sideways only: scrollIntoView would also move the page.
    void tick().then(() => {
      const el = list.querySelector('[aria-selected="true"]');
      if (!(el instanceof HTMLElement)) return;
      const right = el.offsetLeft + el.offsetWidth;
      if (el.offsetLeft < list.scrollLeft) list.scrollLeft = el.offsetLeft;
      else if (right > list.scrollLeft + list.clientWidth)
        list.scrollLeft = right - list.clientWidth;
    });
  });

  /**
   * Only the selected tab is in the Tab order, so the arrow keys, Home and
   * End are the way to the others (WAI-ARIA tabs, automatic activation).
   */
  function onKeydown(event) {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const at = tabs.findIndex((t) => t.active);
    const last = tabs.length - 1;
    const next = {
      ArrowRight: at >= last ? 0 : at + 1,
      ArrowLeft: at <= 0 ? last : at - 1,
      Home: 0,
      End: last,
    }[event.key];
    if (next === undefined || next === at || !tabs[next]) return;
    event.preventDefault();
    const key = tabs[next].key;
    tabs[next].select();
    void tick().then(() =>
      tabList
        ?.querySelector(`[data-watch-tab="${CSS.escape(key)}"]`)
        ?.focus({ preventScroll: true }),
    );
  }
</script>

<div class="tab-row">
  <div
    class="pg-tabs tabs"
    role="tablist"
    aria-label="Watch views"
    bind:this={tabList}
    data-watch-tabs
  >
    {#each tabs as t (t.key)}
      <button
        type="button"
        role="tab"
        class="pg-tab tab"
        aria-selected={t.active}
        tabindex={t.active ? 0 : -1}
        onclick={t.select}
        onkeydown={onKeydown}
        data-watch-tab={t.key}
      >
        {#if t.pinned}<svg
            class="pin"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            aria-label="Pinned"
            ><path d="M12 17v5" /><path d="M9 3h6l-1 6 4 4H6l4-4z" /></svg
          >{/if}
        <span class="truncate">{t.label}</span>
        {#if t.badge > 0}<span
            class="pg-tab-count is-warn"
            aria-label="{t.badge} need you">{t.badge}</span
          >{/if}
      </button>
    {/each}
  </div>
  {#if trailing}
    <div class="trailing" data-watch-more-dashboards>
      {@render trailing()}
    </div>
  {/if}
</div>

<style>
  /*
   * The row draws the hairline as an inset shadow, so "More dashboards"
   * sits on the same rule as the tabs and the active tab's underline covers
   * it inside the tab list's box (a negative offset would be clipped by the
   * sideways scroller, or draw a stray vertical scrollbar).
   */
  .tab-row {
    display: flex;
    align-items: center;
    gap: var(--space-8);
    box-shadow: inset 0 -1px 0 var(--border-subtle);
  }
  .tabs {
    flex: 1 1 auto;
    min-width: 0;
    margin: 0;
    border-bottom: 0;
    /* Sideways scroll only: a vertical overflow drew a stray scrollbar. */
    overflow-y: hidden;
    overscroll-behavior-x: contain;
  }
  .tab {
    max-width: 16rem;
  }
  .tab[aria-selected="true"]::after {
    bottom: 0;
  }
  .pin {
    width: 12px;
    height: 12px;
    flex: none;
    color: var(--text-tertiary);
  }
  .trailing {
    flex: none;
  }
  @media (max-width: 767px) {
    .tabs {
      height: 44px;
    }
  }
</style>
