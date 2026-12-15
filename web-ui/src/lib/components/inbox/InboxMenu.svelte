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
   *   variant?: string,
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
    variant = "",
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
    // A menu that grows (the picker's Offline group expanding, a filter
    // narrowing it) re-places so an upward menu stays above its anchor.
    const ro =
      typeof ResizeObserver === "function" ? new ResizeObserver(place) : null;
    if (el) ro?.observe(el);
    return () => {
      ro?.disconnect();
      anchor?.setAttribute("aria-expanded", "false");
      document.removeEventListener("pointerdown", onPointer, true);
      window.removeEventListener("resize", place);
    };
  });
</script>

<!-- A picker holds a filter field as well as its rows, which a `menu` may
     not own: it is a popover dialog around the menu of agents instead. -->
<div
  bind:this={el}
  class="menu {variant ? `is-${variant}` : ''}"
  role={variant === "picker" ? "dialog" : "menu"}
  tabindex="-1"
  aria-label={label || (variant === "picker" ? "Choose an agent" : undefined)}
  {style}
  onkeydown={onKeydown}
>
  {@render children()}
</div>
