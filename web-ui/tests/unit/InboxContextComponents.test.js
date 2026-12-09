// @vitest-environment jsdom
import { cleanup, render, within } from "@testing-library/svelte";
import { afterEach, describe, expect, it } from "vitest";

import ContextDrawer from "../../src/lib/components/inbox/ContextDrawer.svelte";
import RecipientNotice from "../../src/lib/components/inbox/RecipientNotice.svelte";
import ThreadHeader from "../../src/lib/components/inbox/ThreadHeader.svelte";
import { WS, inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const claude = {
  id: "actor:claude_on_dev",
  display: "claude on dev",
  host: "dev",
  lifecycle: "active",
  wake_state: "online",
};

afterEach(() => cleanup());

describe("ContextDrawer", () => {
  it("names the owner and reads rulings as question and answer, never raw ids", () => {
    const h = inboxHarness({ agents: [claude] });
    h.show(
      { thread_id: "t1", subject: "S", mailbox: "inbox", owner_agent: claude },
      {
        participants: [
          { id: "actor:david", display: "David Z", kind: "human" },
        ],
        context: {
          ref: "card:launch",
          title: "Launch",
          owner: "actor:claude_on_dev",
          state: "on track",
          sibling_threads: [],
          evidence: [],
          standing_rulings: [
            {
              id: "R-20261201-01",
              ref: "ruling:R-20261201-01",
              question: "Merge the calibration?",
              answer: "Merge after the rerun",
            },
          ],
        },
      },
    );
    const view = render(ContextDrawer, {
      props: { open: true },
      context: h.context,
    });
    const drawer = view.container.querySelector(
      "[data-component='ContextDrawer']",
    );
    expect(drawer.textContent).toContain("claude");
    expect(drawer.textContent).toMatch(/claude\s+owns\s+it/);
    expect(drawer.textContent).not.toMatch(/actor:/);
    const rulings = drawer.querySelector("[data-context-rulings]");
    expect(rulings.textContent).toContain("Merge the calibration?");
    expect(rulings.textContent).toContain("Merge after the rerun");
    expect(rulings.textContent).not.toMatch(/ruling:/);
    expect(
      within(rulings).getByRole("link", { name: /Merge the calibration/ }),
    ).toHaveProperty("href", expect.stringContaining("/r/ruling%3A"));
  });

  it("humanizes an owner nobody can resolve", () => {
    const h = inboxHarness();
    h.show(
      { thread_id: "t2", subject: "S", mailbox: "inbox" },
      {
        context: {
          ref: "card:x",
          title: "X",
          owner: "actor:ghost_on_box",
          standing_rulings: [],
        },
      },
    );
    const view = render(ContextDrawer, {
      props: { open: true },
      context: h.context,
    });
    expect(view.container.textContent).toContain("ghost on box");
    expect(view.container.textContent).not.toMatch(/actor:/);
  });
});

/** @param {EventTarget} target */
function tab(target, { shiftKey = false } = {}) {
  const event = new KeyboardEvent("keydown", {
    key: "Tab",
    shiftKey,
    bubbles: true,
    cancelable: true,
  });
  target.dispatchEvent(event);
  return event;
}

describe("ContextDrawer focus", () => {
  it("is modal, keeps Tab inside and returns focus to the opener", async () => {
    const h = inboxHarness();
    h.show(
      { thread_id: "t5", subject: "S", mailbox: "inbox" },
      { context: { ref: "card:y", title: "Y", standing_rulings: [] } },
    );
    const opener = document.createElement("button");
    document.body.append(opener);
    opener.focus();
    const view = render(ContextDrawer, {
      props: { open: true },
      context: h.context,
    });
    const drawer = view.getByRole("dialog", { name: "Initiative context" });
    expect(drawer.getAttribute("aria-modal")).toBe("true");
    const stops = [...drawer.querySelectorAll("button, a[href]")];
    expect(stops).toContain(document.activeElement);
    stops.at(-1).focus();
    expect(tab(stops.at(-1)).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(stops[0]);
    expect(tab(stops[0], { shiftKey: true }).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(stops.at(-1));

    // Chrome on the tabindex="-1" shell, and the page behind the scrim.
    drawer.focus();
    expect(tab(drawer, { shiftKey: true }).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(stops.at(-1));
    drawer.focus();
    expect(tab(drawer).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(stops[0]);
    opener.focus();
    expect(tab(opener).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(stops[0]);

    await view.rerender({ open: false });
    expect(document.activeElement).toBe(opener);
    expect(tab(opener).defaultPrevented).toBe(false);
    expect(document.activeElement).toBe(opener);
    opener.remove();
  });

  it("holds Tab on the dialog when it has no controls", async () => {
    const h = inboxHarness();
    const opener = document.createElement("button");
    document.body.append(opener);
    opener.focus();
    const view = render(ContextDrawer, {
      props: { open: true },
      context: h.context,
    });
    const drawer = view.getByRole("dialog", { name: "Initiative context" });
    expect(document.activeElement).toBe(drawer);
    const forward = tab(drawer);
    expect(forward.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(drawer);
    const back = tab(drawer, { shiftKey: true });
    expect(back.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(drawer);
    await view.rerender({ open: false });
    expect(document.activeElement).toBe(opener);
    opener.remove();
  });
});

describe("ThreadHeader crumb", () => {
  it("links the subject even when the detail has no context", () => {
    const h = inboxHarness();
    const thread = {
      thread_id: "t3",
      subject: "Loop health",
      mailbox: "inbox",
      workspaceKey: WS,
      subject_ref: "",
    };
    const key = h.show(thread, {
      context: null,
      entries: [
        {
          kind: "proposal",
          id: "p",
          loop_facts: [{ card_ref: "card:sweep", title: "Nightly sweep" }],
        },
      ],
    });
    const row = h.store.rowByKey(key);
    const view = render(ThreadHeader, {
      props: { row, now: NOW },
      context: h.context,
    });
    const crumb = view.container.querySelector("[data-subject-ref]");
    expect(crumb.tagName).toBe("A");
    expect(crumb.textContent).toBe("Nightly sweep");
    expect(crumb.getAttribute("href")).toBe("/r/card%3Asweep");
  });

  it("opens the drawer from the crumb when the context is there", () => {
    const h = inboxHarness();
    const key = h.show(
      {
        thread_id: "t4",
        subject: "S",
        mailbox: "inbox",
        subject_ref: "card:a",
        subject_item: { ref: "card:a", title: "Ship A" },
      },
      { context: { ref: "card:a", title: "Ship A", standing_rulings: [] } },
    );
    const view = render(ThreadHeader, {
      props: { row: h.store.rowByKey(key), now: NOW },
      context: h.context,
    });
    const crumb = view.container.querySelector("[data-subject-ref]");
    expect(crumb.tagName).toBe("BUTTON");
    crumb.click();
    expect(h.store.drawer).toBe(true);
  });
});

describe("RecipientNotice", () => {
  const SYSTEM = {
    id: "system",
    display: "System",
    actor_kind: "system",
    lifecycle: "active",
    wake_state: "offline",
  };

  it("explains a System owner's fallback", () => {
    const h = inboxHarness({ agents: [claude] });
    const key = h.show({
      thread_id: "t5",
      subject: "S",
      mailbox: "inbox",
      owner_agent: SYSTEM,
    });
    const view = render(RecipientNotice, {
      props: { rowKey: key, workspaceKey: WS },
      context: h.context,
    });
    const notice = view.container.querySelector("[data-recipient-notice]");
    expect(notice.dataset.recipientNotice).toBe("system");
    expect(notice.textContent).toBe(
      "System doesn’t take replies · sending to claude",
    );
    expect(h.store.recipientFor(key).id).toBe(claude.id);
  });

  it("says when nobody can receive replies", () => {
    const h = inboxHarness({ agents: [] });
    const key = h.show({
      thread_id: "t6",
      subject: "S",
      mailbox: "inbox",
      owner_agent: SYSTEM,
    });
    const view = render(RecipientNotice, {
      props: { rowKey: key, workspaceKey: WS },
      context: h.context,
    });
    expect(view.container.textContent).toContain(
      "No active agents available to receive replies",
    );
    expect(h.store.recipientFor(key)).toBeNull();
  });

  it("is silent for an active owner", () => {
    const h = inboxHarness({ agents: [claude] });
    const key = h.show({
      thread_id: "t7",
      subject: "S",
      mailbox: "inbox",
      owner_agent: claude,
    });
    const view = render(RecipientNotice, {
      props: { rowKey: key, workspaceKey: WS },
      context: h.context,
    });
    expect(view.container.querySelector("[data-recipient-notice]")).toBeNull();
  });
});
