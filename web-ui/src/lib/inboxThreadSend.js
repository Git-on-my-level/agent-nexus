/**
 * Durable sends for the threaded Inbox ("never lose user input").
 *
 * Before a reply, pick, compose or fork leaves the device, its full request
 * (including the client-generated `request_key`) is written to the private
 * local-work store under the reader's scope. It stays there until core
 * confirms it; an uncertain failure (timeout, 5xx, offline) keeps it, and
 * the retry reuses the same key so core applies it at most once. A
 * definitive failure keeps the text so the reader can edit or copy it.
 *
 * Where no verified reader scope exists (the hosted unified inbox, which is
 * outside any one workspace), records live in memory for the tab.
 */
import { randomUUID } from "./cryptoFallback.js";

export const SEND_KIND = "inbox-thread-send";

export function newRequestKey() {
  return randomUUID();
}

/** The draft target for a thread's reply composer. */
export function replyDraftTarget(workspaceKey, threadId) {
  return `inbox-thread:${workspaceKey}:${threadId}:reply`;
}

/**
 * @typedef {{ action: string, workspaceKey: string, threadId: string, body: Record<string, any>, createdAt: number }} SendRecord
 * @typedef {{
 *   save: (scope: string, target: string, value: SendRecord | null) => Promise<unknown>,
 *   list: (scope: string) => Promise<Array<{ target: string, value: SendRecord }>>,
 *   usable: (scope: string) => boolean,
 *   saveDraft?: (scope: string, target: string, value: string | null, options?: { onlyIfMatches?: string }) => Promise<unknown>,
 * }} SendPersistence
 */

/** Persistence backed by `localWorkStore`, loaded lazily so tests stay light. */
export function localWorkPersistence() {
  const load = () =>
    Promise.all([import("./localWorkStore.js"), import("./localWorkScope.js")]);
  let usableFn = null;
  // `usable` stays false until this resolves. Callers must await `ready`
  // first, or a send that lands during that gap is kept only in memory and
  // a reload never retries it.
  const ready = load().then(([, scopeMod]) => {
    usableFn = scopeMod.canUseLocalWorkScope;
  });
  return {
    ready: () => ready,
    usable: (scope) => Boolean(scope && usableFn?.(scope)),
    async save(scope, target, value) {
      await ready;
      if (!usableFn?.(scope)) return;
      const [store] = await load();
      return store.saveLocalWork(scope, SEND_KIND, target, value, {
        deletionReason: value === null ? "confirmed" : "",
      });
    },
    async list(scope) {
      await ready;
      if (!usableFn?.(scope)) return [];
      const [store] = await load();
      const rows = await store.listLocalWork(scope, SEND_KIND);
      return rows.map((r) => ({ target: r.target, value: r.value }));
    },
    /** Write (or, with `null`, delete as sent) a composer's device draft. */
    async saveDraft(scope, target, value, options) {
      await ready;
      if (!usableFn?.(scope)) return;
      const [store] = await load();
      if (value === null && options?.onlyIfMatches !== undefined) {
        const current = await store.loadLocalWork(scope, "draft", target);
        if (
          typeof current === "string" &&
          current.trim() !== String(options.onlyIfMatches).trim()
        ) {
          return;
        }
      }
      return store.saveLocalWork(scope, "draft", target, value, {
        deletionReason: value === null ? "sent" : "",
      });
    },
  };
}

/**
 * @param {{ persistence?: SendPersistence | null }} [options]
 */
export function createSendJournal({ persistence = null } = {}) {
  /** @type {Map<string, Map<string, SendRecord>>} */
  const memory = new Map();
  const bucket = (scope) => {
    if (!memory.has(scope)) memory.set(scope, new Map());
    return memory.get(scope);
  };
  const durableNow = (scope) => Boolean(persistence?.usable(scope));
  const durable = async (scope) => {
    if (typeof persistence?.ready === "function") await persistence.ready();
    return durableNow(scope);
  };

  return {
    /** True when records for `scope` survive a reload. */
    durable: durableNow,
    /**
     * Persist before sending. Resolves once stored; rejects when a durable
     * scope cannot save (the caller must not send then).
     * @param {string} scope
     * @param {SendRecord} record
     */
    async record(scope, record) {
      const target = `${record.workspaceKey}|${record.threadId}|${record.action}|${record.body.request_key}`;
      if (await durable(scope)) await persistence.save(scope, target, record);
      bucket(scope).set(target, record);
      return target;
    },
    async confirm(scope, target) {
      bucket(scope).delete(target);
      if (await durable(scope)) await persistence.save(scope, target, null);
    },
    /** Every unconfirmed record for the scope, oldest first. */
    async pending(scope) {
      const merged = new Map(bucket(scope));
      if (await durable(scope)) {
        for (const row of await persistence.list(scope)) {
          if (row?.value) merged.set(row.target, row.value);
        }
      }
      return [...merged.entries()]
        .map(([target, value]) => ({ target, ...value }))
        .sort((a, b) => a.createdAt - b.createdAt);
    },
    /**
     * Delete the reply composer's device draft (the `use:durableDraft`
     * record) once its text is journaled. Without this, a composer that
     * unmounted before the clear would restore the sent text on return and
     * a second Send would post it again. When `expectedText` is given, only
     * deletes a draft that still matches it so newer text saved in another
     * tab is preserved. Never rejects.
     */
    async clearReplyDraft(scope, workspaceKey, threadId, expectedText) {
      const options =
        expectedText !== undefined
          ? { onlyIfMatches: expectedText }
          : undefined;
      return writeDraft(scope, workspaceKey, threadId, null, options);
    },
    /** Put text back into the device draft (Undo during the hold). */
    async restoreReplyDraft(scope, workspaceKey, threadId, value) {
      return writeDraft(scope, workspaceKey, threadId, String(value ?? ""));
    },
  };

  async function writeDraft(scope, workspaceKey, threadId, value, options) {
    if (typeof persistence?.saveDraft !== "function") return false;
    try {
      if (!(await durable(scope))) return false;
      if (options !== undefined) {
        await persistence.saveDraft(
          scope,
          replyDraftTarget(workspaceKey, threadId),
          value,
          options,
        );
      } else {
        await persistence.saveDraft(
          scope,
          replyDraftTarget(workspaceKey, threadId),
          value,
        );
      }
      return true;
    } catch {
      return false;
    }
  }
}

/** Wait `ms`, resolving early (false) when `signal` aborts. */
export function delay(ms, signal) {
  return new Promise((resolve) => {
    if (signal?.aborted) return resolve(false);
    const timer = setTimeout(() => resolve(true), ms);
    signal?.addEventListener?.(
      "abort",
      () => {
        clearTimeout(timer);
        resolve(false);
      },
      { once: true },
    );
  });
}

/**
 * Send with the same body (same `request_key`) until core answers
 * definitively. Uncertain failures back off and retry up to `attempts`.
 * @template T
 * @param {() => Promise<T>} send
 * @param {{ attempts?: number, baseMs?: number, signal?: AbortSignal }} [options]
 * @returns {Promise<T>}
 */
export async function sendWithRetry(
  send,
  { attempts = 4, baseMs = 800, signal } = {},
) {
  let lastError;
  for (let i = 0; i < attempts; i += 1) {
    try {
      return await send();
    } catch (error) {
      lastError = error;
      if (!error?.uncertain || i === attempts - 1) throw error;
      const ok = await delay(baseMs * 2 ** i, signal);
      if (!ok) throw error;
    }
  }
  throw lastError;
}
