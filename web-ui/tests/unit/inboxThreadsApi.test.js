import { describe, expect, it, vi } from "vitest";
import {
  InboxApiError,
  buildQuery,
  createInboxThreadsClient,
  hostedWorkspacePrefix,
  joinInboxPath,
} from "../../src/lib/api/inboxThreads.js";

function recorder(
  response = { ok: true, status: 200, json: async () => ({ ok: 1 }) },
) {
  const calls = [];
  const fetchFn = vi.fn(async (url, init) => {
    calls.push({
      url,
      init,
      body: init.body ? JSON.parse(init.body) : undefined,
    });
    return typeof response === "function" ? response(url, init) : response;
  });
  return { calls, fetchFn };
}

describe("threaded inbox client", () => {
  it("builds workspace-relative and hosted paths", () => {
    expect(joinInboxPath("", "/inbox/threads")).toBe("/inbox/threads");
    expect(joinInboxPath("/ws/acme/omi/", "inbox/threads")).toBe(
      "/ws/acme/omi/inbox/threads",
    );
    expect(hostedWorkspacePrefix("acme", "omi ws")).toBe("/ws/acme/omi%20ws");
    expect(hostedWorkspacePrefix("", "omi")).toBe("");
    expect(buildQuery({ mailbox: "waiting", q: " ", limit: 50 })).toBe(
      "?mailbox=waiting&limit=50",
    );
  });

  it("lists with query params, routing headers and no body", async () => {
    const { calls, fetchFn } = recorder();
    const client = createInboxThreadsClient({
      fetchFn,
      resolvePath: (p) => `/app${p}`,
      headers: () => ({ "x-anx-workspace-slug": "omi", empty: "" }),
    });
    await client.list({ mailbox: "inbox", filter: "unread" });
    expect(calls[0].url).toBe("/app/inbox/threads?mailbox=inbox&filter=unread");
    expect(calls[0].init.method).toBe("GET");
    expect(calls[0].init.headers.get("x-anx-workspace-slug")).toBe("omi");
    expect(calls[0].init.headers.has("empty")).toBe(false);
    expect(calls[0].init.body).toBeUndefined();
  });

  it("routes every endpoint under the hosted prefix and injects the actor", async () => {
    const { calls, fetchFn } = recorder();
    const client = createInboxThreadsClient({
      basePrefix: "/ws/acme/omi",
      fetchFn,
      actorId: () => "actor:me",
    });
    await client.get("t/1");
    await client.compose({ subject: "s", body: "b", request_key: "k0" });
    await client.reply("t1", { body: "hi", request_key: "k1" });
    await client.decide("t1", {
      inbox_item_id: "i",
      proposal_index: 0,
      request_key: "k2",
    });
    await client.resolve("t1", { request_key: "k3" });
    await client.reopen("t1", { request_key: "k4" });
    await client.snooze("t1", { until: null, request_key: "k5" });
    await client.read("t1", { unread: false });
    await client.reroute("t1", { to_actor_id: "actor:x", request_key: "k6" });
    await client.fork("t1", { subject: "s", request_key: "k7" });
    await client.getSettings();
    await client.putSettings({ default_recipient_actor_id: null });
    expect(calls.map((c) => `${c.init.method} ${c.url}`)).toEqual([
      "GET /ws/acme/omi/inbox/threads/t%2F1",
      "POST /ws/acme/omi/inbox/threads",
      "POST /ws/acme/omi/inbox/threads/t1/reply",
      "POST /ws/acme/omi/inbox/threads/t1/decide",
      "POST /ws/acme/omi/inbox/threads/t1/resolve",
      "POST /ws/acme/omi/inbox/threads/t1/reopen",
      "POST /ws/acme/omi/inbox/threads/t1/snooze",
      "POST /ws/acme/omi/inbox/threads/t1/read",
      "POST /ws/acme/omi/inbox/threads/t1/reroute",
      "POST /ws/acme/omi/inbox/threads/t1/fork",
      "GET /ws/acme/omi/inbox/settings",
      "PUT /ws/acme/omi/inbox/settings",
    ]);
    expect(calls[2].body).toEqual({
      body: "hi",
      request_key: "k1",
      actor_id: "actor:me",
    });
    expect(calls[2].init.headers.get("content-type")).toBe("application/json");
  });

  it("marks network failures and 5xx on writes as uncertain, 4xx as definitive", async () => {
    const down = createInboxThreadsClient({
      fetchFn: async () => {
        throw new TypeError("offline");
      },
    });
    await expect(down.reply("t", { body: "x" })).rejects.toMatchObject({
      uncertain: true,
      status: 0,
    });

    const busy = createInboxThreadsClient({
      fetchFn: async () => ({ ok: false, status: 503, json: async () => ({}) }),
    });
    await expect(busy.reply("t", { body: "x" })).rejects.toMatchObject({
      uncertain: true,
      status: 503,
    });

    const gone = createInboxThreadsClient({
      fetchFn: async () => ({
        ok: false,
        status: 404,
        json: async () => ({
          error: { code: "not_found", message: "raw core detail" },
        }),
      }),
    });
    const error = await gone.get("t").catch((e) => e);
    expect(error).toBeInstanceOf(InboxApiError);
    expect(error).toMatchObject({
      uncertain: false,
      status: 404,
      code: "not_found",
    });
    expect(error.message).toBe("This thread no longer exists.");
  });

  it("rethrows an aborted read instead of wrapping it", async () => {
    const abort = new AbortController();
    abort.abort();
    const client = createInboxThreadsClient({
      fetchFn: async (_url, init) => {
        if (init.signal?.aborted)
          throw new DOMException("aborted", "AbortError");
        return { ok: true, status: 200, json: async () => ({}) };
      },
    });
    await expect(client.list({ signal: abort.signal })).rejects.toMatchObject({
      name: "AbortError",
    });
  });
});
