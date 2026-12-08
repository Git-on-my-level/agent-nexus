/**
 * Small text helpers shared by the Docs list and reader.
 */

/**
 * Agent-written comments are frequently "Update on <document title>". A row
 * that already shows the title gains nothing from a second line repeating
 * it, so a comment that is the title plus filler is not shown.
 */
const COMMENT_FILLER = new Set([
  "a",
  "about",
  "an",
  "change",
  "changed",
  "changes",
  "comment",
  "for",
  "new",
  "note",
  "on",
  "re",
  "the",
  "to",
  "update",
  "updated",
  "updates",
]);

export function commentRestatesTitle(body, title) {
  const normalizedTitle = String(title ?? "")
    .trim()
    .toLowerCase();
  if (!normalizedTitle) return false;
  const normalizedBody = String(body ?? "")
    .trim()
    .toLowerCase();
  if (!normalizedBody.includes(normalizedTitle)) return false;
  const remainder = normalizedBody
    .replace(normalizedTitle, " ")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
  if (!remainder) return true;
  return remainder.split(/\s+/).every((word) => COMMENT_FILLER.has(word));
}

/** Truncate to a quiet single-line preview (adds an ellipsis when cut). */
export function previewText(value, max = 80) {
  const text = String(value ?? "").trim();
  return text.length <= max ? text : `${text.slice(0, max).trimEnd()}…`;
}

export function isHttpUrl(value) {
  return /^https?:\/\//i.test(String(value ?? "").trim());
}

/** Non-empty, trimmed tags of a document. */
export function docTags(doc) {
  return (Array.isArray(doc?.tags) ? doc.tags : [])
    .map((tag) => String(tag ?? "").trim())
    .filter(Boolean);
}
