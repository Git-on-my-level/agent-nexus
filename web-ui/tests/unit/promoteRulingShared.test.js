// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { authenticatedAgent } from "../../src/lib/authSession.js";
import PromoteRulingPreview from "../../src/lib/components/decide/PromoteRulingPreview.svelte";
import PromoteRulingModal from "../../src/lib/components/inbox/PromoteRulingModal.svelte";
import { createInboxThreadsClient } from "../../src/lib/api/inboxThreads.js";
import {
  RULINGS_PAGE_LIMIT,
  loadSupersededRuling,
  promotePreview,
  rulingMatchKey,
  submitPromoteRuling,
  supersededRuling,
} from "../../src/lib/promoteRulingSubmit.js";
import { inboxHarness } from "./inboxHarness.js";

const draft = () => ({
  askRef: "event:ask-1",
  question: "Merge the calibration?",
  answer: "Merge",
  kind: "answer",
});

function deferred() {
  let resolve;
  const promise = new Promise((r) => (resolve = r));
  return { promise, resolve };
}

beforeEach(() => {
  localStorage.clear();
  authenticatedAgent.set({ actor_id: "human:alex" });
});
afterEach(() => {
  authenticatedAgent.set(null);
  cleanup();
});

describe("submitPromoteRuling", () => {
  it("freezes body and key before the first await; later edits never leak", async () => {
    const gate = deferred();
    const persist = vi.fn(async () => {
      await gate.promise;
      return true;
    });
    const clear = vi.fn(async () => true);
    const send = vi.fn(async () => ({ ruling: { id: "R-1", kind: "answer" } }));
    const d = draft();
    const started = submitPromoteRuling({
      scope: "s",
      epoch: 1,
      draft: d,
      send,
      persist,
      clear,
    });
    expect(started.problem).toBe("");
    // Journal written synchronously, before any await.
    expect(persist).toHaveBeenCalledTimes(1);
    expect(persist.mock.calls[0][2]).toMatchObject({
      answer: "Merge",
      idempotency_key: started.key,
    });
    d.answer = "Hold";
    d.kind = "not_a_decision";
    gate.resolve();
    const outcome = await started.outcome;
    expect(outcome.status).toBe("saved");
    expect(outcome.message).toContain("Merge the calibration?");
    expect(send).toHaveBeenCalledWith({
      ask_ref: "event:ask-1",
      kind: "answer",
      answer: "Merge",
      idempotency_key: started.key,
    });
    expect(Object.isFrozen(started.submission)).toBe(true);
  });

  it("reuses the key for an unchanged retry, mints one after an edit", () => {
    const send = vi.fn(() => new Promise(() => {}));
    const opts = {
      scope: "s",
      epoch: 1,
      send,
      persist: vi.fn(async () => true),
    };
    const first = submitPromoteRuling({ ...opts, draft: draft() });
    const again = submitPromoteRuling({
      ...opts,
      draft: draft(),
      pendingKey: first.key,
      pendingBody: first.bodyKey,
    });
    expect(again.key).toBe(first.key);
    const edited = submitPromoteRuling({
      ...opts,
      draft: { ...draft(), answer: "Hold" },
      pendingKey: first.key,
      pendingBody: first.bodyKey,
    });
    expect(edited.key).not.toBe(first.key);
  });

  it("refuses an invalid draft or a missing transport without journaling", () => {
    const persist = vi.fn();
    expect(
      submitPromoteRuling({
        scope: "s",
        draft: { ...draft(), answer: "" },
        send: vi.fn(),
        persist,
      }).problem,
    ).toBe("Write the answer the ruling gives.");
    expect(
      submitPromoteRuling({ scope: "s", draft: draft(), send: null, persist })
        .problem,
    ).toMatch(/can’t save rulings/);
    expect(persist).not.toHaveBeenCalled();
  });

  it("reports failures as copy, and never resolves into a closed form", async () => {
    const error = Object.assign(new Error("x"), { status: 409 });
    const failed = submitPromoteRuling({
      scope: "s",
      epoch: 1,
      draft: draft(),
      send: vi.fn(async () => {
        throw error;
      }),
      persist: vi.fn(async () => true),
    });
    expect(await failed.outcome).toEqual({
      status: "failed",
      message:
        "This ask is still open. Answer it first, then make it a ruling.",
    });
    let alive = true;
    const gone = submitPromoteRuling({
      scope: "s",
      epoch: 1,
      draft: draft(),
      send: vi.fn(async () => ({ ruling: {} })),
      persist: vi.fn(async () => {
        alive = false;
        return true;
      }),
      alive: () => alive,
    });
    expect(await gone.outcome).toEqual({ status: "aborted" });
  });
});

describe("superseded ruling (Core's replacement key)", () => {
  const rulings = [
    {
      id: "R-old",
      kind: "answer",
      question: "merge the calibration?",
      answer: "Hold",
      requester: "",
      active: true,
      created_at: "2026-11-01T00:00:00Z",
    },
    {
      id: "R-newer",
      kind: "answer",
      question: "Merge the calibration?",
      answer: "Wait a day",
      requester: "",
      active: true,
      created_at: "2026-12-01T00:00:00Z",
    },
    {
      id: "R-revoked",
      kind: "answer",
      question: "Merge the calibration?",
      answer: "No",
      active: false,
      created_at: "2026-12-05T00:00:00Z",
    },
    {
      id: "R-fyi-claude",
      kind: "not_a_decision",
      question: "Merge the calibration?",
      requester: "claude",
      active: true,
      created_at: "2026-12-02T00:00:00Z",
    },
    { id: "R-other", kind: "answer", question: "Deploy?", active: true },
  ];

  it("matches title key and kind: the newest active answer ruling", () => {
    expect(supersededRuling(rulings, draft()).id).toBe("R-newer");
    expect(
      supersededRuling(rulings, { ...draft(), question: "New?" }),
    ).toBeNull();
    expect(supersededRuling(null, draft())).toBeNull();
  });

  it("an answer ruling is never superseded by a not_a_decision promotion", () => {
    const answerOnly = rulings.filter((r) => r.kind === "answer");
    expect(
      supersededRuling(
        answerOnly,
        { ...draft(), kind: "not_a_decision" },
        { requesterId: "actor:claude" },
      ),
    ).toBeNull();
  });

  it("a not_a_decision ruling is superseded only for the same requester", () => {
    const fyi = { ...draft(), kind: "not_a_decision" };
    expect(
      supersededRuling(rulings, fyi, { requesterId: "actor:claude" }).id,
    ).toBe("R-fyi-claude");
    expect(
      supersededRuling(rulings, fyi, { requesterId: "actor:codex" }),
    ).toBeNull();
    // And an answer promotion ignores it.
    expect(supersededRuling(rulings, draft()).id).toBe("R-newer");
  });

  it("does not collapse inner whitespace (Core only trims and lower-cases)", () => {
    expect(
      supersededRuling(
        [{ ...rulings[1], question: "Merge  the calibration?" }],
        draft(),
      ),
    ).toBeNull();
  });
});

describe("GET /rulings wire rows (OperatingRuling.JSON)", () => {
  // Exactly what handleOperatingRulingPage serves: top-level kind
  // "operating", the standing key under `match` (title = Core's title_key),
  // `answer` = body, status/active/revoked_at.
  const wire = (over = {}) => ({
    id: "R-20261201-001",
    ref: "ruling:R-20261201-001",
    kind: "operating",
    question: "Merge the calibration?",
    answer: "Wait a day",
    created_by: "human:alex",
    created_at: "2026-12-01T00:00:00Z",
    uses: 3,
    ruling_id: "R-20261201-001",
    scope: "workspace",
    topic: "general",
    body: "Wait a day",
    source_quote: "event:ask-0",
    aliases: null,
    relations: null,
    status: "active",
    active: true,
    content_digest: "R-20261201-001@0011223344556677",
    match: {
      kind: "answer",
      title: "merge the calibration?",
      requester: "",
    },
    source: "event:ask-0",
    decided_by: "alex",
    decided_at: "2026-12-01T00:00:00Z",
    ...over,
  });
  const page = (rows) => ({
    rulings: rows,
    source_revision: 7,
  });

  it("matches a real answer row by match.kind / match.title", async () => {
    const row = wire();
    expect(rulingMatchKey(row)).toEqual({
      kind: "answer",
      titleKey: "merge the calibration?",
      requester: "",
    });
    expect(supersededRuling([row], draft())).toBe(row);
    const client = {
      listStandingRulings: vi.fn(async () => page([row])),
    };
    expect(await loadSupersededRuling(client, draft())).toEqual({
      status: "found",
      ruling: row,
    });
    expect(promotePreview(draft(), { existing: row }).supersedes.text).toBe(
      "Replaces the standing ruling that answers “Wait a day”.",
    );
  });

  it("matches a real not_a_decision row by requester (bare actor id)", () => {
    const row = wire({
      answer: "File this as a tell.",
      body: "File this as a tell.",
      match: {
        kind: "not_a_decision",
        title: "merge the calibration?",
        requester: "claude",
      },
    });
    const fyi = { ...draft(), kind: "not_a_decision" };
    expect(supersededRuling([row], fyi, { requesterId: "actor:claude" })).toBe(
      row,
    );
    expect(
      supersededRuling([row], fyi, { requesterId: "actor:codex" }),
    ).toBeNull();
    expect(supersededRuling([row], draft())).toBeNull();
    expect(promotePreview(fyi, { existing: row }).supersedes.text).toBe(
      "Replaces the standing ruling that files this as an FYI.",
    );
  });

  it("an answer row is not superseded by a not_a_decision promotion", () => {
    expect(
      supersededRuling(
        [wire()],
        { ...draft(), kind: "not_a_decision" },
        { requesterId: "actor:claude" },
      ),
    ).toBeNull();
  });

  it("skips operating rulings without match, and inactive or revoked rows", () => {
    const operating = wire();
    delete operating.match;
    expect(rulingMatchKey(operating)).toBeNull();
    expect(supersededRuling([operating], draft())).toBeNull();
    for (const over of [
      { status: "superseded", active: false },
      { status: "revoked", active: false, revoked_at: "2026-12-02T00:00:00Z" },
      { status: "proposed", active: false },
    ])
      expect(supersededRuling([wire(over)], draft())).toBeNull();
  });

  it("the Inbox modal shows the replaced ruling from a real wire page", async () => {
    const h = inboxHarness();
    h.client.listStandingRulings = vi.fn(async () => page([wire()]));
    const key = h.show({ thread_id: "t5", subject: "S", mailbox: "done" });
    const view = render(PromoteRulingModal, {
      props: { rowKey: key, draft: draft(), onClose: vi.fn() },
      context: h.context,
    });
    await waitFor(() =>
      expect(
        view.container.querySelector("[data-promote-supersedes]").dataset
          .promoteSupersedes,
      ).toBe("found"),
    );
    expect(view.container.textContent).toContain("Wait a day");
  });
});

describe("loadSupersededRuling", () => {
  const full = (n, extra = {}) =>
    Array.from({ length: n }, (_, i) => ({
      id: `R-${i}`,
      kind: "answer",
      question: `Other ${i}?`,
      active: true,
      ...extra,
    }));

  it("is unavailable, never 'none', when the list cannot be read", async () => {
    expect(await loadSupersededRuling({}, draft())).toEqual({
      status: "unavailable",
    });
    expect(
      await loadSupersededRuling(
        { listStandingRulings: vi.fn(async () => Promise.reject(new Error())) },
        draft(),
      ),
    ).toEqual({ status: "unavailable" });
    // not_a_decision is keyed by requester: unknown requester, unknown answer.
    expect(
      await loadSupersededRuling(
        { listStandingRulings: vi.fn(async () => ({ rulings: [] })) },
        { ...draft(), kind: "not_a_decision" },
      ),
    ).toEqual({ status: "unavailable" });
  });

  it("says none only after a short last page", async () => {
    const client = {
      listStandingRulings: vi.fn(async () => ({ rulings: [] })),
    };
    expect(await loadSupersededRuling(client, draft())).toEqual({
      status: "none",
    });
  });

  it("a capped page without a match is partial, not none", async () => {
    const client = {
      listStandingRulings: vi.fn(async () => ({
        rulings: full(RULINGS_PAGE_LIMIT),
      })),
    };
    expect(await loadSupersededRuling(client, draft())).toEqual({
      status: "partial",
    });
  });

  it("follows next_cursor to find a match", async () => {
    const match = {
      id: "R-late",
      kind: "answer",
      question: "Merge the calibration?",
      answer: "Ship",
      active: true,
    };
    const client = {
      listStandingRulings: vi.fn(async ({ after } = {}) =>
        after === "c1"
          ? { rulings: [match] }
          : { rulings: full(RULINGS_PAGE_LIMIT), next_cursor: "c1" },
      ),
    };
    const result = await loadSupersededRuling(client, draft());
    expect(result).toEqual({ status: "found", ruling: match });
    expect(client.listStandingRulings).toHaveBeenLastCalledWith({
      after: "c1",
    });
  });

  it("the Inbox client exposes GET /rulings", async () => {
    const fetchImpl = vi.fn(
      async () =>
        new Response(JSON.stringify({ rulings: [] }), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
    );
    const client = createInboxThreadsClient({ fetchFn: fetchImpl });
    expect(typeof client.listStandingRulings).toBe("function");
    await client.listStandingRulings({ after: "c2" });
    const [url, init] = fetchImpl.mock.calls[0];
    expect(String(url)).toMatch(/\/rulings\?after=c2$/);
    expect(init.method).toBe("GET");
  });
});

describe("preview", () => {
  const existing = {
    id: "R-newer",
    kind: "answer",
    question: "Merge the calibration?",
    answer: "Wait a day",
  };

  it("states scope, a plain summary and what it replaces", () => {
    const p = promotePreview(draft(), { workspace: "omi", existing });
    expect(p.scope).toEqual([
      { label: "Workspace", value: "omi" },
      { label: "Applies to", value: "Any agent that asks" },
    ]);
    expect(p.summary).toBe(
      "When an agent asks “Merge the calibration?”, it gets “Merge” without asking you.",
    );
    expect(p.supersedes.text).toBe(
      "Replaces the standing ruling that answers “Wait a day”.",
    );
    const fyi = promotePreview(
      { ...draft(), kind: "not_a_decision" },
      { requester: "claude" },
    );
    expect(fyi.scope[1]).toEqual({ label: "Applies to", value: "claude" });
    expect(fyi.summary).toContain("filed as an FYI");
    expect(fyi.supersedes).toBeNull();
  });

  it("renders every check state, and never hangs on Checking…", async () => {
    const view = render(PromoteRulingPreview, {
      props: { draft: draft(), workspace: "omi" },
    });
    const line = () =>
      view.container.querySelector("[data-promote-supersedes]");
    // No check passed: unavailable, not a spinner.
    expect(line().dataset.promoteSupersedes).toBe("unavailable");
    expect(line().textContent).toContain(
      "Couldn’t check existing standing rulings",
    );
    const states = [
      [{ status: "loading" }, "Checking for an existing standing ruling"],
      [{ status: "none" }, "No standing ruling covers this question yet."],
      [{ status: "partial" }, "Couldn’t check every standing ruling"],
      [{ status: "found", ruling: existing }, "Wait a day"],
    ];
    for (const [check, copy] of states) {
      await view.rerender({ draft: draft(), check });
      expect(line().dataset.promoteSupersedes).toBe(check.status);
      expect(line().textContent).toContain(copy);
    }
  });

  it("the Inbox modal resolves the check through the real client shape", async () => {
    const h = inboxHarness();
    h.client.listStandingRulings = vi.fn(async () => ({
      rulings: [{ ...existing, active: true, requester: "" }],
    }));
    const key = h.show({ thread_id: "t2", subject: "S", mailbox: "done" });
    const view = render(PromoteRulingModal, {
      props: {
        rowKey: key,
        draft: draft(),
        requester: "claude",
        requesterId: "actor:claude",
        onClose: vi.fn(),
      },
      context: h.context,
    });
    const preview = view.container.querySelector("[data-promote-preview]");
    expect(preview.textContent).toContain("omi");
    await waitFor(() =>
      expect(
        view.container.querySelector("[data-promote-supersedes]").dataset
          .promoteSupersedes,
      ).toBe("found"),
    );
    expect(preview.textContent).toContain("Wait a day");
  });

  it("re-checks when the kind changes, never per keystroke", async () => {
    const h = inboxHarness();
    h.client.listStandingRulings = vi.fn(async () => ({ rulings: [] }));
    const key = h.show({ thread_id: "t4", subject: "S", mailbox: "done" });
    const view = render(PromoteRulingModal, {
      props: {
        rowKey: key,
        draft: draft(),
        requesterId: "actor:claude",
        onClose: vi.fn(),
      },
      context: h.context,
    });
    await waitFor(() =>
      expect(h.client.listStandingRulings).toHaveBeenCalledTimes(1),
    );
    const answer = view.container.querySelector("#nx-promote-answer");
    await fireEvent.input(answer, { target: { value: "Merge now" } });
    await fireEvent.input(answer, { target: { value: "Merge now!" } });
    expect(h.client.listStandingRulings).toHaveBeenCalledTimes(1);
    await fireEvent.click(view.getByLabelText(/It isn’t a decision/));
    await waitFor(() =>
      expect(h.client.listStandingRulings).toHaveBeenCalledTimes(2),
    );
  });

  it("the Inbox modal settles to unavailable without a list method", async () => {
    const h = inboxHarness();
    const key = h.show({ thread_id: "t3", subject: "S", mailbox: "done" });
    const view = render(PromoteRulingModal, {
      props: { rowKey: key, draft: draft(), onClose: vi.fn() },
      context: h.context,
    });
    await waitFor(() =>
      expect(
        view.container.querySelector("[data-promote-supersedes]").dataset
          .promoteSupersedes,
      ).toBe("unavailable"),
    );
  });
});
