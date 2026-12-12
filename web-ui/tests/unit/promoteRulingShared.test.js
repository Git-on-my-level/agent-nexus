// @vitest-environment jsdom
import { cleanup, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { authenticatedAgent } from "../../src/lib/authSession.js";
import PromoteRulingPreview from "../../src/lib/components/decide/PromoteRulingPreview.svelte";
import PromoteRulingModal from "../../src/lib/components/inbox/PromoteRulingModal.svelte";
import {
  loadSupersededRuling,
  promotePreview,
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

describe("superseded ruling and preview", () => {
  const rulings = [
    {
      id: "R-old",
      kind: "answer",
      question: "merge the  calibration?",
      answer: "Hold",
      active: true,
      created_at: "2026-11-01T00:00:00Z",
    },
    {
      id: "R-newer",
      kind: "answer",
      question: "Merge the calibration?",
      answer: "Wait a day",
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
    { id: "R-other", kind: "answer", question: "Deploy?", active: true },
  ];

  it("finds the newest active ruling for the same question or ask", () => {
    expect(supersededRuling(rulings, draft()).id).toBe("R-newer");
    expect(
      supersededRuling(
        [{ id: "R-ask", source_ask_ref: "event:ask-1", active: true }],
        { ...draft(), question: "" },
      ).id,
    ).toBe("R-ask");
    expect(
      supersededRuling(rulings, { ...draft(), question: "New?" }),
    ).toBeNull();
    expect(supersededRuling(null, draft())).toBeNull();
  });

  it("says unknown, not 'none', when the list cannot be read", async () => {
    expect(await loadSupersededRuling({}, draft())).toBeUndefined();
    expect(
      await loadSupersededRuling(
        { listStandingRulings: vi.fn(async () => Promise.reject(new Error())) },
        draft(),
      ),
    ).toBeUndefined();
    expect(
      await loadSupersededRuling(
        { listStandingRulings: vi.fn(async () => ({ rulings: [] })) },
        draft(),
      ),
    ).toBeNull();
  });

  it("states scope, a plain summary and what it replaces", () => {
    const p = promotePreview(draft(), {
      workspace: "omi",
      existing: rulings[1],
    });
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

  it("renders the three preview states", async () => {
    const view = render(PromoteRulingPreview, {
      props: { draft: draft(), workspace: "omi", existing: null },
    });
    const box = view.container.querySelector("[data-promote-supersedes]");
    expect(box.dataset.promoteSupersedes).toBe("none");
    expect(box.textContent).toContain("No standing ruling covers this");
    await view.rerender({ draft: draft(), existing: undefined });
    expect(
      view.container.querySelector("[data-promote-supersedes]").dataset
        .promoteSupersedes,
    ).toBe("unknown");
    await view.rerender({ draft: draft(), existing: rulings[1] });
    expect(
      view.container.querySelector("[data-promote-supersedes]").textContent,
    ).toContain("Wait a day");
  });

  it("the Inbox modal shows the preview with the ruling it replaces", async () => {
    const h = inboxHarness();
    h.client.listStandingRulings = vi.fn(async () => ({ rulings }));
    const key = h.show({ thread_id: "t2", subject: "S", mailbox: "done" });
    const view = render(PromoteRulingModal, {
      props: {
        rowKey: key,
        draft: draft(),
        requester: "claude",
        onClose: vi.fn(),
      },
      context: h.context,
    });
    const preview = view.container.querySelector("[data-promote-preview]");
    expect(preview.textContent).toContain("omi");
    expect(preview.textContent).toContain("Any agent that asks");
    await waitFor(() =>
      expect(
        view.container.querySelector("[data-promote-supersedes]").dataset
          .promoteSupersedes,
      ).toBe("replaces"),
    );
    expect(preview.textContent).toContain("Wait a day");
  });
});
