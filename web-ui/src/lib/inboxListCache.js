/**
 * The last thread list seen for each Inbox query (scope, mailbox, search,
 * filters). Switching mailbox or workspace paints that list at once while the
 * store reads the current one quietly, so a list the reader has already seen
 * never falls back to a skeleton or an empty state.
 *
 * Memory only, and owned by one store: the store clears it whenever its
 * reader changes, and a denied thread is removed from every list.
 */
export const LIST_CACHE_MAX = 24;
export const LIST_CACHE_MAX_AGE_MS = 10 * 60_000;

/** @param {{ scope: string, mailbox: string, q: string, filters: Record<string, boolean> }} query */
export function listQueryKey({ scope, mailbox, q, filters }) {
  return JSON.stringify([scope, mailbox, String(q ?? "").trim(), filters]);
}

export function createInboxListCache({
  max = LIST_CACHE_MAX,
  maxAgeMs = LIST_CACHE_MAX_AGE_MS,
  now = () => Date.now(),
} = {}) {
  /** @type {Map<string, { scope: string, mailbox: string, plain: boolean, rows: any[], at: number }>} */
  const entries = new Map();

  return {
    get size() {
      return entries.size;
    },

    /** `{ rows, at }` last seen for `key`; null when unseen or too old to show. */
    get(key) {
      const entry = entries.get(key);
      if (!entry) return null;
      if (now() - entry.at > maxAgeMs) {
        entries.delete(key);
        return null;
      }
      entries.delete(key);
      entries.set(key, entry);
      return { rows: entry.rows, at: entry.at };
    },

    /** Remember `rows`, read at time `at`, as the list for `key`. */
    set(key, rows, at = now()) {
      let query;
      try {
        query = JSON.parse(key);
      } catch {
        return;
      }
      const [scope, mailbox, q, filters] = query;
      entries.delete(key);
      entries.set(key, {
        scope,
        mailbox,
        plain: !q && !Object.values(filters ?? {}).some(Boolean),
        rows,
        at,
      });
      while (entries.size > max) entries.delete(entries.keys().next().value);
    },

    /**
     * Fold a thread's latest summary into every list: update it where it
     * still belongs, drop it where it has moved out, and add it to the
     * unfiltered list of the mailbox it moved into.
     */
    apply(row) {
      for (const entry of entries.values()) {
        const has = entry.rows.some((r) => r.key === row.key);
        const belongs =
          entry.mailbox === row.mailbox &&
          (entry.scope === "all" || entry.scope === row.workspaceKey);
        if (has)
          entry.rows = belongs
            ? entry.rows.map((r) => (r.key === row.key ? { ...r, ...row } : r))
            : entry.rows.filter((r) => r.key !== row.key);
        else if (belongs && entry.plain) entry.rows = [...entry.rows, row];
      }
    },

    /** Merge a few fields (such as `unread`) into a thread wherever it is. */
    patch(key, fields) {
      for (const entry of entries.values())
        if (entry.rows.some((r) => r.key === key))
          entry.rows = entry.rows.map((r) =>
            r.key === key ? { ...r, ...fields } : r,
          );
    },

    remove(key) {
      for (const entry of entries.values())
        if (entry.rows.some((r) => r.key === key))
          entry.rows = entry.rows.filter((r) => r.key !== key);
    },

    clear() {
      entries.clear();
    },
  };
}
