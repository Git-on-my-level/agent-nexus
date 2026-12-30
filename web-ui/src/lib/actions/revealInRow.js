/**
 * Centres the active item in its horizontally scrolling row. Only the row
 * moves: `scrollIntoView` would also scroll the page to a row below the fold.
 *
 * @param {HTMLElement} node
 * @param {boolean} active
 */
export function revealInRow(node, active) {
  const update = (isActive) => {
    const row = node.parentElement;
    if (!isActive || !row) return;
    const item = node.getBoundingClientRect();
    row.scrollLeft +=
      item.left -
      row.getBoundingClientRect().left -
      (row.clientWidth - item.width) / 2;
  };
  update(active);
  return { update };
}
