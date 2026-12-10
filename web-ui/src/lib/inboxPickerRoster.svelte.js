/**
 * Recipient-picker rosters for the threaded Inbox: the full bounded agent
 * list per workspace (`?agents=all`) and server-side search past its cap.
 * Owned by one `InboxThreadsStore`, which clears it with its reader.
 */
export class InboxPickerRoster {
  #loaded = new Set();
  #agents = $state({});
  #totals = $state({});

  /** @param {import("./inboxThreadsStore.svelte.js").InboxThreadsStore} store */
  constructor(store) {
    this.store = store;
  }

  agents(workspaceKey) {
    return this.#agents[workspaceKey] ?? null;
  }

  /** `{ total, truncated }` from the picker roster, or null (older core). */
  totals(workspaceKey) {
    return this.#totals[workspaceKey] ?? null;
  }

  /**
   * Server-side picker search (`agents=all&agent_q=`) for rosters past the
   * 100-agent cap. Read-only: the cached roster and lists stay untouched.
   */
  async search(workspaceKey, q, { signal } = {}) {
    const client = this.store.workspace(
      String(workspaceKey ?? "").trim(),
    )?.client;
    const term = String(q ?? "").trim();
    if (!client?.list || !term) return null;
    const body = await client.list({
      limit: 1,
      agents: "all",
      agent_q: term,
      signal,
    });
    const agents = Array.isArray(body?.agents) ? body.agents : null;
    if (!agents) return null;
    return {
      agents: agents.map((agent, pickerRank) => ({ ...agent, pickerRank })),
      total: Number.isInteger(body?.agents_total)
        ? body.agents_total
        : agents.length,
      truncated: body?.agents_truncated === true,
    };
  }

  /** Fetch the full bounded agent roster (?agents=all) for recipient pickers. */
  async ensureAll(workspaceKey) {
    const store = this.store;
    const key = String(workspaceKey ?? "").trim();
    if (!key || this.#loaded.has(key)) return;
    const client = store.workspace(key)?.client;
    if (!client?.list) return;
    this.#loaded.add(key);
    const epoch = store.epoch;
    try {
      const body = await client.list({ limit: 1, agents: "all" });
      if (store.epoch !== epoch) return;
      const agents = Array.isArray(body?.agents) ? body.agents : null;
      if (!agents) {
        this.#loaded.delete(key);
        return;
      }
      this.#agents = {
        ...this.#agents,
        [key]: agents.map((agent, pickerRank) => ({ ...agent, pickerRank })),
      };
      if (Number.isInteger(body?.agents_total))
        this.#totals = {
          ...this.#totals,
          [key]: {
            total: body.agents_total,
            truncated: body?.agents_truncated === true,
          },
        };
      const cur = store.perWorkspace[key] ?? {};
      store.perWorkspace = {
        ...store.perWorkspace,
        [key]: {
          ...cur,
          agents,
          default_recipient_actor_id:
            body?.default_recipient_actor_id ??
            cur.default_recipient_actor_id ??
            "",
        },
      };
    } catch (error) {
      if (epoch !== store.epoch) return;
      if ([401, 403].includes(error?.status)) store.clearReader();
      this.#loaded.delete(key);
    }
  }

  /** The agent set changed: read each roster again on next use. */
  expire() {
    this.#loaded.clear();
  }

  clear() {
    this.#loaded.clear();
    this.#agents = {};
    this.#totals = {};
  }
}
