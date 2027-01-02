export class InboxApiError extends Error {
  /**
   * @param {string} message
   * @param {{ status?: number, code?: string, uncertain?: boolean }} [info]
   */
  constructor(message, { status = 0, code = "", uncertain = false } = {}) {
    super(message);
    this.name = "InboxApiError";
    this.status = status;
    this.code = code;
    /** True when the request may have reached core: keep its key and retry. */
    this.uncertain = uncertain;
  }
}

/** Statuses where core may already have applied the write. */
const UNCERTAIN_STATUSES = new Set([0, 408, 425, 429, 500, 502, 503, 504, 524]);

const FRIENDLY = {
  401: "Your session ended. Sign in again to continue.",
  403: "You do not have access to this thread.",
  404: "This thread no longer exists.",
  409: "This thread changed while you were acting on it. Refresh and try again.",
};

/** @param {unknown} value */
function text(value) {
  return String(value ?? "").trim();
}

/** Join a base prefix and an API path without doubling slashes. */
export function joinInboxPath(basePrefix, path) {
  const base = text(basePrefix).replace(/\/+$/, "");
  const tail = path.startsWith("/") ? path : `/${path}`;
  return `${base}${tail}`;
}

/** Hosted unified prefix for one workspace. */
export function hostedWorkspacePrefix(organizationSlug, workspaceSlug) {
  const org = text(organizationSlug);
  const ws = text(workspaceSlug);
  if (!org || !ws) return "";
  return `/ws/${encodeURIComponent(org)}/${encodeURIComponent(ws)}`;
}

/** @param {Record<string, unknown>} query */
export function buildQuery(query = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    const v = text(value);
    if (v) params.set(key, v);
  }
  const out = params.toString();
  return out ? `?${out}` : "";
}

async function readError(response) {
  let code = "";
  let message = "";
  try {
    const body = await response.json();
    const err = body?.error ?? body;
    code = text(err?.code);
    message = text(err?.message);
  } catch {
    /* Non-JSON error bodies are never echoed. */
  }
  const friendly =
    FRIENDLY[response.status] ||
    (message && message.length < 200 ? message : "") ||
    "The workspace could not complete this right now.";
  return new InboxApiError(friendly, {
    status: response.status,
    code,
    uncertain: UNCERTAIN_STATUSES.has(response.status),
  });
}

/**
 * @param {{
 *   basePrefix?: string,
 *   fetchFn?: typeof fetch,
 *   resolvePath?: (path: string) => string,
 *   headers?: () => Record<string, string>,
 *   actorId?: () => string,
 *   timeoutMs?: number,
 * }} [options]
 */
export function createInboxThreadsClient(options = {}) {
  const {
    basePrefix = "",
    fetchFn = (...args) => globalThis.fetch(...args),
    resolvePath = (path) => path,
    headers = () => ({}),
    actorId = () => "",
    timeoutMs = 30_000,
  } = options;

  async function request(method, path, { body, query, signal, blob = false } = {}) {
    const url =
      resolvePath(joinInboxPath(basePrefix, path)) + buildQuery(query);
    const sendHeaders = new Headers({ accept: blob ? "image/*" : "application/json" });
    for (const [name, value] of Object.entries(headers() ?? {})) {
      if (text(value)) sendHeaders.set(name, text(value));
    }
    let payload;
    if (body !== undefined) {
      sendHeaders.set("content-type", "application/json");
      const actor = text(actorId());
      payload = JSON.stringify(
        actor && !body.actor_id ? { ...body, actor_id: actor } : body,
      );
    }
    const timeout =
      typeof AbortSignal !== "undefined" && AbortSignal.timeout
        ? AbortSignal.timeout(timeoutMs)
        : undefined;
    const combined =
      signal && timeout && AbortSignal.any
        ? AbortSignal.any([signal, timeout])
        : signal || timeout;
    let response;
    try {
      response = await fetchFn(url, {
        method,
        headers: sendHeaders,
        body: payload,
        signal: combined,
        credentials: "same-origin",
      });
    } catch (error) {
      if (signal?.aborted) throw error;
      throw new InboxApiError(
        "The workspace did not answer. Your message is saved and will be retried.",
        { status: 0, uncertain: method !== "GET" },
      );
    }
    if (!response.ok) throw await readError(response);
    if (response.status === 204) return null;
    try {
      return await (blob ? response.blob() : response.json());
    } catch {
      throw new InboxApiError("The workspace sent an unreadable answer.", {
        status: response.status,
        uncertain: method !== "GET",
      });
    }
  }

  const thread = (id, tail = "") =>
    `/inbox/threads/${encodeURIComponent(text(id))}${tail}`;
  const post = (path, body, signal) => request("POST", path, { body, signal });

  return {
    basePrefix,
    /** @param {{ mailbox?: string, q?: string, filter?: string, subject_ref?: string, limit?: number, cursor?: string, agents?: "all", agent_q?: string, signal?: AbortSignal }} [args] */
    list({ signal, ...query } = {}) {
      return request("GET", "/inbox/threads", { query, signal });
    },
    get(id, { signal, entriesBefore } = {}) {
      const query = entriesBefore ? { entries_before: entriesBefore } : undefined;
      return request("GET", thread(id), { query, signal });
    },
    /** An ask's image as a Blob, read with the same credentials. */
    attachment(id, { signal } = {}) {
      return request("GET", `/attachments/${encodeURIComponent(text(id))}`, {
        signal,
        blob: true,
      });
    },
    reply(id, body, { signal } = {}) {
      return post(thread(id, "/reply"), body, signal);
    },
    /** A human note on the thread: no turn change and no wake. */
    note(id, body, { signal } = {}) {
      return post(thread(id, "/note"), body, signal);
    },
    decide(id, body, { signal } = {}) {
      return post(thread(id, "/decide"), body, signal);
    },
    resolve(id, body, { signal } = {}) {
      return post(thread(id, "/resolve"), body, signal);
    },
    reopen(id, body, { signal } = {}) {
      return post(thread(id, "/reopen"), body, signal);
    },
    snooze(id, body, { signal } = {}) {
      return post(thread(id, "/snooze"), body, signal);
    },
  };
}
