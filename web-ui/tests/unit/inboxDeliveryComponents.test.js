// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it, vi } from "vitest";

import DeliveryNotice from "../../src/lib/components/inbox/DeliveryNotice.svelte";
import ThreadComposer from "../../src/lib/components/inbox/ThreadComposer.svelte";
import ThreadTimeline from "../../src/lib/components/inbox/ThreadTimeline.svelte";
import { inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const claudeA = {
  id: "actor:claude_a",
  display: "claude",
  host: "box-a",
  lifecycle: "active",
  wake_state: "online",
};
const claudeB = { ...claudeA, id: "actor:claude_b", host: "box-b" };

afterEach(() => cleanup());

function failedThread(delivery = {}, owner = claudeA) {
  return {
    thread_id: "t1",
    subject: "Ship the fix",
    mailbox: "waiting",
    owner_agent: owner,
    delivery: {
      state: "failed",
      failure_reason: "runtime_unavailable",
      target_host: owner.host,
      retryable: true,
      finished_at: "2026-12-09T11:58:00Z",
      ...delivery,
    },
  };
}

function setup(thread, { agents = [claudeA, claudeB], entries = [] } = {}) {
  const h = inboxHarness({ agents });
  h.store.ensureAllAgents = vi.fn(async () => {});
  Object.assign(h.actions, {
    reply: vi.fn(async () => null),
    reroute: vi.fn(async () => null),
    retryDelivery: vi.fn(async () => null),
  });
  const key = h.show(thread, { entries });
  const row = { ...thread, key, workspaceKey: "acme/omi" };
  return { h, key, row };
}

const reply = (id, body, at = "2026-12-09T11:57:00Z") => ({
  id,
  kind: "message",
  actor: { kind: "human" },
  body,
  created_at: at,
});

describe("DeliveryNotice", () => {
  it("says the reply is saved, why the wake failed, and offers the next steps", async () => {
    const { h, row } = setup(failedThread());
    const view = render(DeliveryNotice, {
      props: { row, now: NOW },
      context: h.context,
    });
    const text = view.container.textContent;
    expect(text).toContain("Your reply is in the thread.");
    expect(text).toMatch(
      /claude\s*didn't pick it up — the agent runtime could not start\./,
    );

    const retry = view.getByRole("button", { name: "Retry wake" });
    expect(retry.title).toBe(
      "Wakes claude on box-a again. Doesn't re-post your message.",
    );
    await fireEvent.click(retry);
    expect(h.actions.retryDelivery).toHaveBeenCalledWith(row.key);

    // Same name on another host: the hand-off says which one.
    await fireEvent.click(
      view.getByRole("button", { name: "Hand to claude on box-b" }),
    );
    expect(h.actions.reroute).toHaveBeenCalledWith(claudeB.id, row.key);

    await fireEvent.click(view.getByRole("button", { name: "Other…" }));
    expect(h.context.get([...h.context.keys()][0]).openMenu).toHaveBeenCalled();

    expect(view.container.querySelector(".delivery-details")).toBeNull();
    await fireEvent.click(view.getByRole("button", { name: /Details/ }));
    const details = view.container.querySelector(".delivery-details");
    expect(details.textContent).toContain("runtime_unavailable");
    expect(details.textContent).toContain("box-a");
  });

  it("hides Retry wake when core says the wake cannot be retried", () => {
    const { h, row } = setup(failedThread({ retryable: false }), {
      agents: [claudeA],
    });
    const view = render(DeliveryNotice, {
      props: { row, now: NOW },
      context: h.context,
    });
    expect(view.queryByRole("button", { name: "Retry wake" })).toBeNull();
    expect(view.queryByRole("button", { name: /^Hand to/ })).toBeNull();
  });

  it("reads a runtime sign-in failure as such", () => {
    const { h, row } = setup(
      failedThread({ failure_reason: "runtime_auth_failed" }),
    );
    const view = render(DeliveryNotice, {
      props: { row, now: NOW },
      context: h.context,
    });
    expect(view.container.textContent).toContain(
      "it needs to sign in on its host",
    );
  });
});

describe("ThreadTimeline delivery notice", () => {
  it("sits directly under the reader's last reply", () => {
    const entries = [
      reply("m1", "First"),
      {
        id: "m2",
        kind: "message",
        actor: claudeA,
        body: "On it",
        created_at: "2026-12-09T11:56:00Z",
      },
      reply("m3", "Please ship"),
    ];
    const { h, row } = setup(failedThread(), { entries });
    const view = render(ThreadTimeline, {
      props: { row, detail: { thread: row, entries }, now: NOW },
      context: h.context,
    });
    const notice = view.container.querySelector(
      "[data-component='DeliveryNotice']",
    );
    expect(notice).not.toBeNull();
    const before = notice.previousElementSibling;
    expect(before.dataset.component).toBe("MessageItem");
    expect(before.textContent).toContain("Please ship");
  });
});

describe("ThreadComposer", () => {
  it("asks before sending text identical to the reply already in the thread", async () => {
    const entries = [reply("m1", "Ship it")];
    const { h, key, row } = setup(failedThread(), { entries });
    h.store.setDraft(key, "Ship it");
    const view = render(ThreadComposer, {
      props: { row, hasProposal: false, decisionVisible: false, onJump() {} },
      context: h.context,
    });
    const warn = view.container.querySelector(".composer-repeat");
    expect(warn.textContent).toMatch(
      /Identical to your reply at .+, already\s+in the thread\./,
    );
    await fireEvent.click(view.getByRole("button", { name: "Send" }));
    expect(h.actions.reply).not.toHaveBeenCalled();
    await fireEvent.click(view.getByRole("button", { name: "Send anyway" }));
    expect(h.actions.reply).toHaveBeenCalledWith(key, "Ship it");
  });

  it("Clear empties the repeated draft", async () => {
    const entries = [reply("m1", "Ship it")];
    const { h, key, row } = setup(failedThread(), { entries });
    h.store.setDraft(key, "Ship it");
    const view = render(ThreadComposer, {
      props: { row, hasProposal: false, decisionVisible: false, onJump() {} },
      context: h.context,
    });
    await fireEvent.click(view.getByRole("button", { name: "Clear" }));
    expect(h.store.drafts[key]).toBe("");
  });

  it("says the reply is saved in the placeholder after a failed wake", () => {
    const { h, row } = setup(failedThread());
    const view = render(ThreadComposer, {
      props: { row, hasProposal: false, decisionVisible: false, onJump() {} },
      context: h.context,
    });
    expect(view.getByRole("textbox", { name: "Reply" }).placeholder).toBe(
      "Add more for claude… (your reply is saved)",
    );
  });

  it("names the host on Switch when the online agent has the same name", () => {
    const sleepy = { ...claudeA, wake_state: "answer_only" };
    const thread = {
      thread_id: "t1",
      subject: "S",
      mailbox: "inbox",
      owner_agent: sleepy,
    };
    const { h, row } = setup(thread, { agents: [sleepy, claudeB] });
    const view = render(ThreadComposer, {
      props: { row, hasProposal: false, decisionVisible: false, onJump() {} },
      context: h.context,
    });
    expect(
      view.getByRole("button", { name: "Switch to claude on box-b" }),
    ).toBeTruthy();
    expect(view.container.textContent).toMatch(
      /claude on box-a\s*can’t be woken right now\. It will\s+see your reply at its next check-in\./,
    );
    expect(view.container.textContent).not.toMatch(/no live wake target/);
    expect(view.queryByRole("button", { name: "Switch to claude" })).toBeNull();
  });
});
