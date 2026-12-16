<script>
  import { tooltip } from "$lib/actions/tooltip.js";

  /**
   * "On this page": the document's H1–H3 as quiet tertiary links, unboxed,
   * with a scrollspy that marks the heading nearest the top of the viewport.
   * @type {{ outline: Array<{ id: string, text: string, level: number }>, root: HTMLElement | null, content: string }}
   */
  let { outline, root, content } = $props();

  let activeId = $state("");

  $effect(() => {
    if (typeof window === "undefined" || !root) {
      activeId = "";
      return;
    }
    const ids = outline.map((h) => h.id);
    const el = root;
    void content;
    function recompute() {
      const passed = ids.filter((id) => {
        const heading = el.querySelector(`[id="${CSS.escape(id)}"]`);
        return (
          heading instanceof HTMLElement &&
          heading.getBoundingClientRect().top <= 120
        );
      });
      activeId = passed.at(-1) ?? ids[0] ?? "";
    }
    recompute();
    window.addEventListener("scroll", recompute, {
      passive: true,
      capture: true,
    });
    window.addEventListener("resize", recompute);
    return () => {
      window.removeEventListener("scroll", recompute, { capture: true });
      window.removeEventListener("resize", recompute);
    };
  });

  function scrollTo(id) {
    const heading = root?.querySelector(`[id="${CSS.escape(id)}"]`);
    if (heading instanceof HTMLElement) {
      heading.scrollIntoView({ behavior: "smooth", block: "start" });
      activeId = id;
    }
  }
</script>

<nav class="doc-outline" aria-label="Document outline">
  <p class="doc-outline-label">On this page</p>
  <ul>
    {#each outline as heading (heading.id)}
      <li>
        <button
          type="button"
          class="doc-outline-item"
          class:is-active={activeId === heading.id}
          style={`padding-left: ${(heading.level - 1) * 0.75}rem;`}
          onclick={() => scrollTo(heading.id)}
          use:tooltip={{ text: heading.text, ifClipped: true }}
        >
          {heading.text}
        </button>
      </li>
    {/each}
  </ul>
</nav>

<style>
  .doc-outline {
    position: sticky;
    top: var(--space-24);
  }
  .doc-outline-label {
    margin-bottom: var(--space-6);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
    color: var(--text-secondary);
  }
  .doc-outline-item {
    display: block;
    width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    padding-block: 3px;
    text-align: left;
    font-size: var(--text-sm);
    color: var(--text-tertiary);
    transition: color var(--dur-1);
  }
  .doc-outline-item:hover {
    color: var(--text-secondary);
  }
  .doc-outline-item.is-active {
    color: var(--text-primary);
    font-weight: var(--weight-medium);
  }
</style>
