/**
 * Marks a horizontal scroller with which sides hold more content, so CSS can
 * anchor its first column and fade its far edge only when there is a reason:
 * `data-more-left` once scrolled, `data-more-right` until the end.
 *
 * @param {HTMLElement} node
 */
export function scrollEdges(node) {
  const update = () => {
    const rest = node.scrollWidth - node.clientWidth - node.scrollLeft;
    node.toggleAttribute("data-more-left", node.scrollLeft > 1);
    node.toggleAttribute("data-more-right", rest > 1);
  };
  const sizer =
    typeof ResizeObserver === "function" ? new ResizeObserver(update) : null;
  sizer?.observe(node);
  if (node.firstElementChild) sizer?.observe(node.firstElementChild);
  node.addEventListener("scroll", update, { passive: true });
  update();
  return {
    destroy() {
      sizer?.disconnect();
      node.removeEventListener("scroll", update);
    },
  };
}
