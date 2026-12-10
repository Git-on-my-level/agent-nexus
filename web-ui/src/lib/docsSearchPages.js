/**
 * Docs search pages at 50. A common word is followed through its cursor so
 * the list does not quietly stop at the first page, but the reader sees the
 * first page as soon as it arrives and each further page as it lands.
 */

/** Further pages followed after the first. */
export const SEARCH_PAGE_CEILING = 5;

/**
 * @param {(args: { q: string, cursor?: string }) => Promise<any>} search
 * @param {string} q
 * @param {{
 *   isCurrent: () => boolean,
 *   onPage: (documents: any[]) => void,
 *   ceiling?: number,
 * }} options `isCurrent` is false once a newer load started: late pages are
 *   then dropped. `onPage` receives every row so far, after each page.
 * @returns {Promise<{ documents: any[], truncated: boolean } | null>} null
 *   when a newer load replaced this one.
 */
export async function searchDocumentPages(
  search,
  q,
  { isCurrent, onPage, ceiling = SEARCH_PAGE_CEILING },
) {
  const first = await search({ q });
  if (!isCurrent()) return null;
  let documents = first?.documents || [];
  let cursor = first?.next_cursor || "";
  onPage(documents);
  for (let pages = 0; cursor && pages < ceiling; pages += 1) {
    const more = await search({ q, cursor });
    if (!isCurrent()) return null;
    documents = [...documents, ...(more?.documents || [])];
    cursor = more?.next_cursor || "";
    onPage(documents);
  }
  return { documents, truncated: Boolean(cursor) };
}
