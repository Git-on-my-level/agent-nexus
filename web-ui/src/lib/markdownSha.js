/**
 * Full 40-hex commit SHAs in rendered prose (`Head: 4e1a6af2…`) break lines
 * mid-word and drown the sentence. This post-pass wraps each one in a
 * `.md-sha` code chip that shows `4e1a6af2…a9e0` with a CSS middle ellipsis:
 * the hidden middle stays in the DOM, so find-in-page, selection and copy
 * still see the whole value. Clicking (or Enter on) the chip copies it.
 *
 * Skips code blocks, links, ref chips and SHAs already wrapped, so it is
 * safe to run again over the same markup.
 */

const SHA = /\b[0-9a-f]{40}\b/gi;
const SKIP = "pre, a, [data-md-ref], .md-sha, .anx-ref-chip, script, style";
const HEAD = 8;
const TAIL = 4;

/** @param {Document} doc @param {string} sha */
function shaChip(doc, sha, inCode) {
  const chip = doc.createElement(inCode ? "span" : "code");
  chip.className = "md-sha";
  chip.setAttribute("data-sha", sha);
  chip.setAttribute("title", `${sha} · click to copy`);
  chip.setAttribute("role", "button");
  chip.setAttribute("tabindex", "0");
  chip.setAttribute("aria-label", `Commit ${sha}, copy`);
  const parts = [
    ["md-sha-head", sha.slice(0, HEAD)],
    ["md-sha-mid", sha.slice(HEAD, sha.length - TAIL)],
    ["md-sha-tail", sha.slice(sha.length - TAIL)],
  ];
  for (const [cls, text] of parts) {
    const span = doc.createElement("span");
    span.className = cls;
    span.textContent = text;
    chip.append(span);
  }
  return chip;
}

/**
 * Wrap every bare 40-hex run under `root`. Returns how many were wrapped.
 * @param {Element} root
 */
export function wrapCommitShas(root) {
  const doc = root?.ownerDocument;
  if (!doc) return 0;
  const walker = doc.createTreeWalker(root, 4 /* NodeFilter.SHOW_TEXT */);
  const targets = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const text = node.nodeValue ?? "";
    if (text.length < 40) continue;
    SHA.lastIndex = 0;
    if (!SHA.test(text)) continue;
    if (node.parentElement?.closest(SKIP)) continue;
    // Top-level text nodes bound an {@html} block; Svelte removes the block
    // by them, so they are never replaced (inline previews keep the SHA).
    if (node.parentNode === root) continue;
    targets.push(node);
  }
  let wrapped = 0;
  for (const node of targets) {
    const text = node.nodeValue ?? "";
    const inCode = Boolean(node.parentElement?.closest("code"));
    const fragment = doc.createDocumentFragment();
    let last = 0;
    SHA.lastIndex = 0;
    for (const match of text.matchAll(SHA)) {
      const at = match.index ?? 0;
      if (at > last) fragment.append(text.slice(last, at));
      fragment.append(shaChip(doc, match[0], inCode));
      last = at + match[0].length;
      wrapped += 1;
    }
    if (last < text.length) fragment.append(text.slice(last));
    node.replaceWith(fragment);
  }
  return wrapped;
}

/**
 * Click / Enter handler for a rendered markdown root: copies the SHA of the
 * chip that was activated. Returns true when it handled the event.
 * @param {Event} event
 */
export function copyShaFromEvent(event) {
  const target = /** @type {Element | null} */ (event.target);
  const chip = target?.closest?.(".md-sha");
  if (!chip) return false;
  if (event.type === "keydown") {
    const key = /** @type {KeyboardEvent} */ (event).key;
    if (key !== "Enter" && key !== " ") return false;
    event.preventDefault();
  }
  const sha = chip.getAttribute("data-sha") || "";
  if (!sha) return false;
  // Let a drag-selection inside the chip copy normally.
  const selection = globalThis.getSelection?.();
  if (event.type === "click" && selection && String(selection).length > 0)
    return false;
  void globalThis.navigator?.clipboard?.writeText?.(sha)?.then?.(
    () => {
      chip.classList.add("is-copied");
      setTimeout(() => chip.classList.remove("is-copied"), 1200);
    },
    () => {},
  );
  return true;
}
