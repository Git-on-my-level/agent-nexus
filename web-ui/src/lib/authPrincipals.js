export async function listAllPrincipals(client, { limit = 200 } = {}) {
  const principals = [];
  const seenCursors = new Set();
  let cursor = "";

  while (true) {
    const response = await client.listPrincipals({
      limit,
      cursor,
    });
    principals.push(...(response.principals ?? []));

    const nextCursor = String(response.next_cursor ?? "").trim();
    if (!nextCursor || seenCursors.has(nextCursor)) {
      break;
    }

    seenCursors.add(nextCursor);
    cursor = nextCursor;
  }

  return principals;
}

/**
 * Every principal, following `next_cursor`, but never more than `maxPages`
 * pages. `complete` is false when the cap stopped the walk, so a caller can
 * say the list is partial instead of silently dropping the rest.
 *
 * @param {{ listPrincipals: (filters: object) => Promise<any> }} client
 * @param {{ limit?: number, maxPages?: number }} [options]
 */
export async function listPrincipalsBounded(
  client,
  { limit = 200, maxPages = 25 } = {},
) {
  const principals = [];
  const seenCursors = new Set();
  let cursor = "";
  let activeHumanCount = 0;
  for (let page = 0; page < maxPages; page += 1) {
    const response = await client.listPrincipals(
      cursor ? { limit, cursor } : { limit },
    );
    principals.push(...(response?.principals ?? []));
    activeHumanCount = response?.active_human_principal_count ?? 0;
    const next = String(response?.next_cursor ?? "").trim();
    if (!next || seenCursors.has(next)) {
      return { principals, activeHumanCount, complete: true };
    }
    seenCursors.add(next);
    cursor = next;
  }
  return { principals, activeHumanCount, complete: false };
}
