<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { isSelectionInside, selectionPillPosition } from "./docSelection.js";

  /**
   * Comment-on-selection for a document body: tracks the live selection
   * inside `root`, shows a viewport-fixed "Comment" pill that follows it
   * (when `showPill`), and binds ⌘⌥M / Ctrl+Alt+M (Google Docs' shortcut,
   * page-wide so it works after focus wandered to the rail). `onComment`
   * receives the selected text. Disabled (`enabled` false) while the editor
   * is open or the doc is in trash.
   * @type {{ root: HTMLElement | null, enabled: boolean, showPill: boolean, onComment: (text: string) => void }}
   */
  let { root, enabled, showPill, onComment } = $props();

  let stashed = $state("");
  let pillPos = $state(
    /** @type {{ top: number, left: number } | null} */ (null),
  );

  /** Re-read the selection (also called on mouseup in the body). */
  export function refresh() {
    if (typeof window === "undefined" || !root) return;
    const sel = window.getSelection?.();
    if (!enabled || !sel || !isSelectionInside(sel, root)) {
      stashed = "";
      pillPos = null;
      return;
    }
    stashed = String(sel.toString() ?? "");
    pillPos = stashed.trim() ? selectionPillPosition(sel) : null;
  }

  function begin() {
    const text = String(stashed ?? "").trim();
    if (!text) return;
    onComment(text);
    // The pill must not linger over the cleared selection while the reader
    // writes in the rail.
    pillPos = null;
  }

  $effect(() => {
    if (typeof window === "undefined") return;
    const onChange = () => refresh();
    window.document.addEventListener("selectionchange", onChange);
    return () =>
      window.document.removeEventListener("selectionchange", onChange);
  });

  // The pill is viewport-fixed and the body scrolls inside the shell, so it
  // re-pins on scroll (capture phase) while a selection is stashed; the
  // selection may leave and re-enter the viewport without a selectionchange.
  const tracked = $derived(Boolean(String(stashed ?? "").trim()));
  $effect(() => {
    if (typeof window === "undefined" || !tracked) return;
    const onViewport = () => refresh();
    window.addEventListener("scroll", onViewport, {
      capture: true,
      passive: true,
    });
    window.addEventListener("resize", onViewport);
    return () => {
      window.removeEventListener("scroll", onViewport, { capture: true });
      window.removeEventListener("resize", onViewport);
    };
  });

  $effect(() => {
    if (typeof window === "undefined") return;
    function onKey(e) {
      const isMod = e.metaKey || e.ctrlKey;
      if (!isMod || !e.altKey || String(e.key ?? "").toLowerCase() !== "m")
        return;
      if (!enabled) return;
      const sel = window.getSelection?.();
      if (!sel || !isSelectionInside(sel, root)) return;
      e.preventDefault();
      stashed = String(sel.toString() ?? "");
      begin();
    }
    window.document.addEventListener("keydown", onKey);
    return () => window.document.removeEventListener("keydown", onKey);
  });
</script>

{#if enabled && showPill && pillPos && String(stashed ?? "").trim()}
  <!-- pointer-events only on the button, so the layer never steals clicks
       from the surrounding text. -->
  <div
    class="doc-comment-pill-layer"
    style={`top: ${pillPos.top}px; left: ${pillPos.left}px;`}
  >
    <button
      type="button"
      class="doc-comment-pill"
      onmousedown={(e) => {
        // Keep the selection: mousedown fires before mouseup → selectionchange.
        e.preventDefault();
      }}
      onclick={begin}
      title="Comment on selection (⌘⌥M)"
    >
      <Icon name="comment" class="h-3.5 w-3.5" />
      Comment
    </button>
  </div>
{/if}

<style>
  .doc-comment-pill-layer {
    position: fixed;
    z-index: var(--z-reader);
    pointer-events: none;
  }
  .doc-comment-pill {
    pointer-events: auto;
    display: inline-flex;
    align-items: center;
    gap: var(--space-6);
    height: 32px;
    padding: 0 var(--space-12) 0 var(--space-10);
    border-radius: var(--radius-full);
    background: var(--bg-elevated);
    border: 1px solid var(--border-subtle);
    box-shadow: var(--shadow-float);
    color: var(--text-primary);
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
  }
  .doc-comment-pill :global(svg) {
    color: var(--accent);
  }
  .doc-comment-pill:hover {
    background: var(--bg-hover);
  }
</style>
