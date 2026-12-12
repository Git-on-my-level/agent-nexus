// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { authenticatedAgent } from "../../src/lib/authSession.js";
import PromoteRulingPanel from "../../src/lib/components/decide/PromoteRulingPanel.svelte";
import PromoteRulingModal from "../../src/lib/components/inbox/PromoteRulingModal.svelte";
import ThreadTimeline from "../../src/lib/components/inbox/ThreadTimeline.svelte";
import { inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const claude = {
  id: "actor:claude",
  display: "claude",
  lifecycle: "active",
  wake_state: "online",
};

beforeEach(() => {
  localStorage.clear();
  authenticatedAgent.set({ actor_id: "human:alex" });
});

afterEach(() => {
  authenticatedAgent.set(null);
  localStorage.clear();
  cleanup();
});

describe("Promote to standing ruling from the Inbox", () => {
  const PROPOSAL = {
    id: "ask-1",
    kind: "proposal",
    status: "answered",
    title: "Merge the calibration?",
    inbox_item_id: "i-1",
    actor: { id: "actor:claude", display: "claude", kind: "agent" },
    created_at: "2026-12-09T10:00:00Z",
    options: [
      { label: "Merge", action: "answer", outcome: "answered" },
      { label: "Hold", action: "answer", outcome: "answered" },
    ],
  };
  const DECISION = {
    id: "resp-1",
    kind: "decision",
    proposal_event_id: "ask-1",
    chosen_text: "Merge",
    can_promote_ruling: true,
    actor: { kind: "human" },
    created_at: "2026-12-09T11:00:00Z",
  };

  it("opens the inline form from the timeline link, keeping the href fallback", async () => {
    const h = inboxHarness({ agents: [claude] });
    const key = h.show(
      {
        thread_id: "t1",
        subject: "Merge?",
        mailbox: "done",
        owner_agent: claude,
      },
      { entries: [PROPOSAL, DECISION] },
    );
    const view = render(ThreadTimeline, {
      props: {
        row: h.store.rowByKey(key),
        detail: h.store.details[key].detail,
        now: NOW,
      },
      context: h.context,
    });
    const link = view.container.querySelector("[data-promote-ruling]");
    expect(link.getAttribute("href")).toBe(
      "/decide/preferences?promote=resp-1",
    );
    await fireEvent.click(link);
    expect(h.store.modal).toBe("promote");
    expect(h.ui.promote).toEqual({
      rowKey: key,
      decisionId: "resp-1",
      draft: {
        askRef: "event:ask-1",
        question: "Merge the calibration?",
        answer: "Merge",
        kind: "answer",
      },
      requester: "claude",
      requesterId: "actor:claude",
    });
  });

  it("saves with POST /rulings and confirms", async () => {
    const h = inboxHarness({ agents: [claude] });
    const key = h.show({ thread_id: "t2", subject: "S", mailbox: "done" });
    const onClose = vi.fn();
    const onSaved = vi.fn();
    const view = render(PromoteRulingModal, {
      props: {
        rowKey: key,
        draft: {
          askRef: "event:ask-1",
          question: "Merge the calibration?",
          answer: "Merge",
          kind: "answer",
        },
        onClose,
        onSaved,
      },
      context: h.context,
    });
    expect(view.getByText("Merge the calibration?")).toBeTruthy();
    const answer = view.getByLabelText("Answer");
    await fireEvent.input(answer, { target: { value: "Merge after rerun" } });
    await fireEvent.click(
      view.container.querySelector("[data-promote-submit]"),
    );
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(h.client.createStandingRuling).toHaveBeenCalledWith({
      ask_ref: "event:ask-1",
      kind: "answer",
      answer: "Merge after rerun",
      idempotency_key: expect.stringMatching(/^promote-/),
    });
    expect(onSaved).toHaveBeenCalled();
    expect(h.store.toast.text).toMatch(/Standing ruling saved/);
  });

  it("keeps the form open with a plain error when the ask is still open", async () => {
    const h = inboxHarness();
    h.client.createStandingRuling.mockRejectedValueOnce(
      Object.assign(new Error("ask_open"), { status: 409, code: "ask_open" }),
    );
    const key = h.show({ thread_id: "t3", subject: "S", mailbox: "inbox" });
    const onClose = vi.fn();
    const view = render(PromoteRulingModal, {
      props: {
        rowKey: key,
        draft: { askRef: "event:a", question: "Q", answer: "", kind: "answer" },
        onClose,
      },
      context: h.context,
    });
    const submit = view.container.querySelector("[data-promote-submit]");
    expect(submit).toHaveProperty("disabled", true);
    await fireEvent.click(view.getByLabelText(/It isn’t a decision/));
    expect(submit).toHaveProperty("disabled", false);
    await fireEvent.click(submit);
    expect(await view.findByRole("alert")).toHaveProperty(
      "textContent",
      expect.stringMatching(/still open/),
    );
    expect(onClose).not.toHaveBeenCalled();
    expect(h.client.createStandingRuling).toHaveBeenCalledWith({
      ask_ref: "event:a",
      kind: "not_a_decision",
      answer: "",
      idempotency_key: expect.stringMatching(/^promote-/),
    });
    const firstKey =
      h.client.createStandingRuling.mock.calls[0][0].idempotency_key;
    await fireEvent.click(submit);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(h.client.createStandingRuling.mock.calls[1][0].idempotency_key).toBe(
      firstKey,
    );
  });
  it("aborts without sending when pre-send draft persistence fails", async () => {
    authenticatedAgent.set(null);
    const h = inboxHarness({ agents: [claude] });
    const key = h.show({ thread_id: "t4", subject: "S", mailbox: "done" });
    const view = render(PromoteRulingModal, {
      props: {
        rowKey: key,
        draft: {
          askRef: "event:ask-2",
          question: "Merge?",
          answer: "Yes",
          kind: "answer",
        },
        onClose: vi.fn(),
      },
      context: h.context,
    });
    await fireEvent.click(
      view.container.querySelector("[data-promote-submit]"),
    );
    expect(await view.findByRole("alert")).toHaveProperty(
      "textContent",
      expect.stringMatching(/device storage/i),
    );
    expect(h.client.createStandingRuling).not.toHaveBeenCalled();
  });
});

describe("/decide/preferences?promote=<event_id>", () => {
  function client() {
    const events = {
      "resp-1": {
        id: "resp-1",
        type: "human_attention_responded",
        payload: { request_event_ref: "event:ask-1", response_text: "Merge" },
      },
      "ask-1": {
        id: "ask-1",
        type: "human_attention_requested",
        payload: { title: "Merge the calibration?" },
      },
    };
    return {
      getEvent: vi.fn(async (id) => {
        if (!events[id]) throw Object.assign(new Error("nf"), { status: 404 });
        return { event: events[id] };
      }),
      createStandingRuling: vi.fn(async () => ({
        ruling: {
          id: "R-1",
          question: "Merge the calibration?",
          kind: "answer",
        },
      })),
    };
  }

  it("prefills from the answered ask and saves", async () => {
    const api = client();
    const view = render(PromoteRulingPanel, {
      props: { eventId: "resp-1", client: api, onDismiss: vi.fn() },
    });
    expect(
      (await view.findByText("Merge the calibration?")).dataset.promoteQuestion,
    ).toBe("");
    const answer = view.container.querySelector("[data-promote-answer]");
    expect(answer.value).toBe("Merge");
    await fireEvent.click(
      view.container.querySelector("[data-promote-submit]"),
    );
    expect(
      await view.findByText(/Standing ruling saved: “Merge the calibration\?”/),
    ).toBeTruthy();
    expect(api.createStandingRuling).toHaveBeenCalledWith({
      ask_ref: "event:ask-1",
      kind: "answer",
      answer: "Merge",
      idempotency_key: expect.stringMatching(/^promote-/),
    });
  });

  it("says when the ask can't be found", async () => {
    const view = render(PromoteRulingPanel, {
      props: { eventId: "nope", client: client(), onDismiss: vi.fn() },
    });
    expect(await view.findByText(/can’t be found/)).toBeTruthy();
  });

  it("keeps agents read-only", async () => {
    const api = client();
    const view = render(PromoteRulingPanel, {
      props: {
        eventId: "resp-1",
        client: api,
        readOnly: true,
        onDismiss: vi.fn(),
      },
    });
    await view.findByText("Merge the calibration?");
    expect(
      view.container.querySelector("[data-promote-submit]"),
    ).toHaveProperty("disabled", true);
    expect(
      view.getByText(/Only people can make a standing ruling/),
    ).toBeTruthy();
  });
});
