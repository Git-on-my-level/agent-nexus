/**
 * The attention surface must not hide an obligation on page two. Follow
 * cursors up to a bound; past it, say so instead of claiming completeness.
 */
export async function listAllPages(fetchPage, key, maxPages = 8) {
  const collected = [];
  const requestedCursors = new Set();
  let cursor;
  let more = false;
  for (let page = 0; page < maxPages; page += 1) {
    // A stalled/cyclic cursor cannot reveal another page. Keep what was
    // fetched and report a partial result instead of repeating the requests.
    if (requestedCursors.has(cursor)) break;
    requestedCursors.add(cursor);
    const result = await fetchPage(cursor);
    collected.push(...(Array.isArray(result?.[key]) ? result[key] : []));
    cursor = result?.next_cursor || "";
    more = Boolean(cursor) || result?.has_more === true;
    if (!cursor) break;
  }
  return {
    [key]: collected,
    has_more: more,
  };
}
