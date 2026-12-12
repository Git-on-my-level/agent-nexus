// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { authenticatedAgent } from "../../src/lib/authSession.js";
import DecisionBlock from "../../src/lib/components/inbox/DecisionBlock.svelte";
import {
  decisionNote,
  draftExcerpt,
  resetDraftDetachments,
  setDraftDetached,
} from "../../src/lib/decisionDraftNote.svelte.js";
import { inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const claude = {
  id: "actor:claude",
  display: "claude",
  lifecycle: "active",
  wake_state: "online",
};
const ASK = {
  id: "ask-d",
  kind: "proposal",
  status: "open",
  title: "Ship the calibration?",
  actor: { id: "actor:claude", display: "claude", kind: "agent" },
  created_at: "2026-12-09T10:00:00Z",
  inbox_item_id: "inbox:ask-d",
  options: [
    { label: "Ship", action: "answer", outcome: "answered" },
    { label: "Hold", action: "answer", outcome: "answered" },
  ],
};
const THREAD = {
  thread_id: "t-d",
  subject: "Calibration",
  mailbox: "inbox",
  owner_agent: claude,
};

function mount({ draft = "" } = {}) {
  const h = inboxHarness({ agents: [claude] });
  const key = h.show(THREAD, { entries: [ASK] });
  if (draft) h.store.setDraft(key, draft);
  const view = render(DecisionBlock, {
    props: { entry: ASK, rowKey: key, now: NOW, subject: THREAD.subject },
    context: h.context,
  });
  return { ...h, key, view };
}

beforeEach(() => {
  localStorage.clear();
  resetDraftDetachments();
  authenticatedAgent.set({ actor_id: "human:alex" });
});

afterEach(() => {
  cleanup();
  authenticatedAgent.set(null);
  localStorage.clear();
});

describe("draftExcerpt / decisionNote", () => {
  it("flattens to one short line", () => {
    expect(draftExcerpt("  one\n\n two  ")).toBe("one two");
    const long = draftExcerpt("x".repeat(200));
    expect([...long]).toHaveLength(60);
    expect(long.endsWith("…")).toBe(true);
  });

  it("drops the draft only for the detached proposal", () => {
    setDraftDetached("row", "a", true);
    expect(decisionNote("row", "a", " note ")).toBe("");
    expect(decisionNote("row", "b", " note ")).toBe("note");
    setDraftDetached("row", "a", false);
    expect(decisionNote("row", "a", " note ")).toBe("note");
  });
});

describe("Decision draft attachment disclosure", () => {
  it("shows the draft excerpt, and Detach sends the choice alone while keeping the draft", async () => {
    const { view, key, store, actions, client } = mount({
      draft: "Ship it, but tell QA first.\nThanks",
    });
    const hint = view.container.querySelector("[data-decision-draft]");
    expect(hint.dataset.decisionDraft).toBe("attached");
    expect(hint.textContent).toContain("Includes your draft");
    expect(
      view.container.querySelector("[data-decision-draft-excerpt]").textContent,
    ).toBe("Ship it, but tell QA first. Thanks");

    await fireEvent.click(
      view.container.querySelector("[data-decision-draft-detach]"),
    );
    expect(
      view.container.querySelector("[data-decision-draft]").dataset
        .decisionDraft,
    ).toBe("detached");

    await fireEvent.click(view.getByRole("radio", { name: /Ship/ }));
    expect(actions.pick).toHaveBeenCalledTimes(1);
    expect(actions.pick.mock.calls[0][4]).toBe("");
    await waitFor(() => expect(client.decide).toHaveBeenCalled());
    const body = client.decide.mock.calls[0][1];
    expect(body.note).toBe("");
    expect(body.response_text).toBe("Ship");
    expect(store.drafts[key]).toBe("Ship it, but tell QA first.\nThanks");
  });

  it("attaches the draft as the note when not detached", async () => {
    const { view, key, store, actions, client } = mount({
      draft: "Tell QA first.",
    });
    await fireEvent.click(view.getByRole("radio", { name: /Hold/ }));
    expect(actions.pick.mock.calls[0][4]).toBe("Tell QA first.");
    await waitFor(() => expect(client.decide).toHaveBeenCalled());
    expect(client.decide.mock.calls[0][1].note).toBe("Tell QA first.");
    expect(store.drafts[key]).toBe("");
  });

  it("keeps the fast path unchanged with no draft", async () => {
    const { view, actions, client } = mount();
    expect(view.container.querySelector("[data-decision-draft]")).toBeNull();
    await fireEvent.click(view.getByRole("radio", { name: /Ship/ }));
    expect(actions.pick).toHaveBeenCalledTimes(1);
    expect(actions.pick.mock.calls[0][4]).toBe("");
    await waitFor(() => expect(client.decide).toHaveBeenCalled());
    expect(client.decide.mock.calls[0][1].note).toBe("");
  });

  it("hides the indicator for a whitespace-only draft", () => {
    const { view } = mount({ draft: "   \n " });
    expect(view.container.querySelector("[data-decision-draft]")).toBeNull();
  });
});
