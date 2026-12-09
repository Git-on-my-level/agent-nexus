<script>
  import { tick } from "svelte";
  import {
    applyDocumentCommentHighlights,
    clearDocumentCommentMarks,
    eventIdsFromDocCommentMark,
  } from "$lib/documentCommentHighlight.js";
  import {
    docCommentBodyFocus,
    docCommentBodyHover,
  } from "$lib/stores/docCommentBodyRailSync.js";

  /**
   * Comment highlights in a rendered document body (no markup of its own):
   * posted comments get a dashed underline, a pending quote a soft fill
   * (pending wins on the same range). Hover and click sync both ways with
   * the discussion rail through `docCommentBodyHover` / `docCommentBodyFocus`
   * (lists, so stacked anchors highlight every thread on that range);
   * `onFocusMarks` runs when a mark is clicked.
   * @type {{
   *   root: HTMLElement | null,
   *   content: string,
   *   posted: Array<{ eventId: string, quote: string }>,
   *   pendingQuote?: string,
   *   onFocusMarks?: (ids: string[]) => void,
   * }}
   */
  let { root, content, posted, pendingQuote = "", onFocusMarks } = $props();

  /**
   * Glow on the marks the rail is hovering or focusing. Re-applied right
   * after every highlight pass too: that pass replaces the `<mark>`s, which
   * would otherwise drop the hover state until the pointer moved.
   */
  function applyGlow() {
    if (!root) return;
    const active = new Set([
      ...($docCommentBodyHover ?? []),
      ...($docCommentBodyFocus ?? []),
    ]);
    const marks = root.querySelectorAll(
      "mark.js-doc-comment-mark[data-event-id]",
    );
    for (const m of Array.from(marks)) {
      const el = /** @type {HTMLElement} */ (m);
      if (m.classList.contains("is-pending")) continue;
      if (!m.classList.contains("is-posted")) continue;
      const on = eventIdsFromDocCommentMark(m).some((id) => active.has(id));
      el.style.outline = "none";
      el.style.backgroundColor = `color-mix(in oklab, var(--accent) ${on ? 24 : 8}%, transparent)`;
      el.style.borderBottomStyle = on ? "solid" : "dashed";
    }
  }

  $effect(() => {
    const el = root;
    if (!el) return;
    const pending = String(pendingQuote ?? "").trim();
    const anchors = posted;
    void content;
    void tick().then(() => {
      if (!root) return;
      applyDocumentCommentHighlights(root, {
        posted: anchors,
        pendingQuote: pending,
      });
      applyGlow();
    });
    return () => clearDocumentCommentMarks(el);
  });

  $effect(() => {
    const el = root;
    if (typeof window === "undefined" || !el) return;
    const markAt = (node) => {
      if (!(node instanceof Node)) return null;
      const elt = node instanceof Element ? node : node.parentElement;
      return elt?.closest("mark.js-doc-comment-mark[data-event-id]") ?? null;
    };
    function onClick(/** @type {MouseEvent} */ e) {
      const m = markAt(e.target);
      if (!m) {
        docCommentBodyFocus.set(null);
        return;
      }
      const ids = eventIdsFromDocCommentMark(m);
      if (ids.length === 0) return;
      e.preventDefault();
      docCommentBodyFocus.set(ids);
      onFocusMarks?.(ids);
    }
    function onPointerOver(/** @type {PointerEvent} */ e) {
      const m = markAt(e.target);
      const ids = m ? eventIdsFromDocCommentMark(m) : [];
      docCommentBodyHover.set(ids.length > 0 ? ids : null);
    }
    function onPointerLeave() {
      docCommentBodyHover.set(null);
    }
    el.addEventListener("click", onClick);
    el.addEventListener("pointerover", onPointerOver);
    el.addEventListener("pointerleave", onPointerLeave);
    return () => {
      el.removeEventListener("click", onClick);
      el.removeEventListener("pointerover", onPointerOver);
      el.removeEventListener("pointerleave", onPointerLeave);
      docCommentBodyHover.set(null);
      docCommentBodyFocus.set(null);
    };
  });

  $effect(() => {
    void root;
    void $docCommentBodyHover;
    void $docCommentBodyFocus;
    applyGlow();
  });
</script>
