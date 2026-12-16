/**
 * A title that fits: the one rule for showing text someone typed (a thread
 * subject, a card title, a ruling's statement) where the UI wants a title.
 *
 * Agents often write a whole paragraph where a subject belongs. Clamping that
 * paragraph cuts it mid-word wherever the box ends. A headline instead ends
 * where the writer ended a thought: the first sentence or clause when one
 * finishes early enough, otherwise the last whole word, then an ellipsis. The
 * full text stays one hover away (see `tooltip`) and in the body.
 */

/** Longest title that still reads as a title, in characters. */
export const HEADLINE_MAX = 120;

/** A break this early would leave a stub ("Note:"), not a title. */
const MIN_LEAD = 24;

/** A break after a sentence or a clause: ". ", "? ", ": ", "; ", " — ". */
const BREAK = /[.?!:;](?=\s)|\s[—–]\s|\s\(\d+\)\s/g;

/**
 * Markdown link syntax reads as noise in a title: `[Label](url)` shows as its
 * label, and an agent mention (`mention://`) as `@Label`. A stored subject
 * cut mid-link (`[@Omi](mention://agent/00b1`) still shows only its label.
 */
const LINK = /\[([^\]\n]*)\]\(([^)\s]*)(?:\s+"[^"]*")?\)?/g;
const BARE_MENTION = /\bmention:\/\/\S*/g;

/** @param {unknown} value */
export function plainTitle(value) {
  return String(value ?? "")
    .replace(LINK, (_, label, href) => {
      const text = String(label).trim();
      if (!/^mention:\/\//i.test(href)) return text || href;
      return !text || text.startsWith("@") ? text : `@${text}`;
    })
    .replace(BARE_MENTION, "");
}

const squash = (value) => plainTitle(value).replace(/\s+/g, " ").trim();

/**
 * @param {unknown} value
 * @param {number} [max]
 * @returns {{ text: string, full: string, cut: boolean }}
 *   `text` to show, `full` for the tooltip and accessible name, `cut` when
 *   they differ.
 */
export function headline(value, max = HEADLINE_MAX) {
  const full = squash(value);
  if (full.length <= max) return { text: full, full, cut: false };
  for (const m of full.matchAll(BREAK)) {
    const end = m.index + (/^[.?!]/.test(m[0]) ? 1 : 0);
    if (end > max) break;
    if (end < MIN_LEAD) continue;
    // "Rule:" reads as a title without its colon; "Ready?" keeps its mark.
    const text = full.slice(0, end).replace(/[.:;,]$/, "");
    return { text, full, cut: true };
  }
  const room = full.slice(0, max);
  const space = room.lastIndexOf(" ");
  const text = (space >= MIN_LEAD ? room.slice(0, space) : room).replace(
    /[\s,;:.–—-]+$/,
    "",
  );
  return { text: `${text}…`, full, cut: true };
}

/**
 * The `use:tooltip` parameter that goes with a headline: always the full
 * text when the headline is shorter, otherwise only while CSS cuts it.
 *
 * @param {{ full: string, cut: boolean }} h
 */
export const headlineTip = (h) => ({ text: h.full, ifClipped: !h.cut });
