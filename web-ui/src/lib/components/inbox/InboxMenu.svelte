<script>
  import { onMount, tick } from "svelte";

  /**
   * Anchored popover menu. Opens next to `anchor`, keeps inside the
   * viewport, moves focus to the first item (unless `keepFocus`), and closes
   * on Escape, outside click or picking an item. Arrow keys move between items.
   *
   * @type {{
   *   anchor: HTMLElement | null,
   *   onClose: (restoreFocus?: boolean) => void,
   *   align?: "left" | "right",
   *   up?: boolean,
   *   keepFocus?: boolean,
   *   label?: string,
   *   children: import("svelte").Snippet,
   * }}
   */
  let {
    anchor,
    onClose,
    align = "left",
    up = false,
    keepFocus = false,
    label = "",
    children,
  } = $props();

  let el = $state(null);
  let style = $state("visibility:hidden");

  function place() {
    if (!el || !anchor) return;
    const r = anchor.getBoundingClientRect();
    const pw = el.offsetWidth;
    const ph = el.offsetHeight;
    let left = align === "right" ? r.right - pw : r.left;
    left = Math.max(8, Math.min(left, window.innerWidth - pw - 8));
    let top = up ? r.top - ph - 6 : r.bottom + 6;
    if (top + ph > window.innerHeight - 8) top = r.top - ph - 6;
    const origin = `${up ? "bottom" : "top"} ${align === "right" ? "right" : "left"}`;
    style = `left:${left}px;top:${Math.max(8, top)}px;transform-origin:${origin}`;
  }

  const items = () => [
    ...(el?.querySelectorAll(".menu-item:not(:disabled)") ?? []),
  ];

  function onKeydown(event) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClose(true);
      return;
    }
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const list = items();
      const i = list.indexOf(document.activeElement);
      const step = event.key === "ArrowDown" ? 1 : -1;
      list[(i + step + list.length) % list.length]?.focus();
    }
  }

  function onPointer(event) {
    if (el?.contains(event.target) || anchor?.contains(event.target)) return;
    onClose(false);
  }

  onMount(() => {
    anchor?.setAttribute("aria-expanded", "true");
    void tick().then(() => {
      place();
      if (!keepFocus) items()[0]?.focus({ preventScroll: true });
    });
    document.addEventListener("pointerdown", onPointer, true);
    window.addEventListener("resize", place);
    return () => {
      anchor?.setAttribute("aria-expanded", "false");
      document.removeEventListener("pointerdown", onPointer, true);
      window.removeEventListener("resize", place);
    };
  });
</script>

<div
  bind:this={el}
  class="menu"
  role="menu"
  tabindex="-1"
  aria-label={label || undefined}
  {style}
  onkeydown={onKeydown}
>
  {@render children()}
</div>
