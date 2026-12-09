/**
 * True while the reader is typing. Single-letter shortcuts must not fire
 * then. Checkboxes, radios and other non-text inputs still count as the page.
 *
 * @param {EventTarget | null | undefined} target
 */
export function isTextEntryTarget(target) {
  if (!target || typeof target !== "object") return false;
  const element = /** @type {HTMLElement} */ (target);
  if (element.isContentEditable) return true;
  const tag = String(element.tagName ?? "").toUpperCase();
  if (tag === "TEXTAREA" || tag === "SELECT") return true;
  if (tag !== "INPUT") return false;
  const type = String(element.getAttribute?.("type") ?? "text").toLowerCase();
  return ![
    "button",
    "checkbox",
    "radio",
    "submit",
    "reset",
    "file",
    "range",
    "color",
  ].includes(type);
}

function isShown(node) {
  if (node.hidden || node.closest?.("[hidden], [inert]")) return false;
  return typeof node.getClientRects === "function"
    ? node.getClientRects().length > 0
    : true;
}

/**
 * True while some other dialog (palette, confirm) owns the keyboard.
 * An open popup (account menu, workspace switcher) counts too. A listbox
 * that is part of a page does not.
 *
 * @param {Element | null} [ownDialog]
 */
export function otherDialogOpen(ownDialog = null) {
  if (typeof document === "undefined") return false;
  if (
    [...document.querySelectorAll('[aria-modal="true"]')].some(
      (node) => node !== ownDialog,
    )
  )
    return true;
  return [
    ...document.querySelectorAll('[aria-haspopup][aria-expanded="true"]'),
  ].some(isShown);
}
