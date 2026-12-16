// @vitest-environment jsdom
import { cleanup, fireEvent, render, within } from "@testing-library/svelte";
import { afterEach, describe, expect, it } from "vitest";

import DecisionBlock from "../../src/lib/components/inbox/DecisionBlock.svelte";
import { KEY, inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const SYSTEM = {
  id: "system",
  display: "System",
  actor_kind: "system",
  lifecycle: "active",
  wake_state: "offline",
};
const claude = {
  id: "actor:claude",
  display: "claude",
  host: "dev-box",
  lifecycle: "active",
  wake_state: "online",
};
const codex = {
  id: "actor:codex",
  display: "codex",
  host: "build-01",
  lifecycle: "active",
  wake_state: "online",
};

const WATCHER = {
  id: "ask-w",
  kind: "proposal",
  status: "open",
  title: "Nightly sweep stopped reporting",
  situation: "The **nightly sweep** has not run for two days.",
  impact: "Stale dashboards for the team.",
  actor: { id: "system", display: "system", kind: "system" },
  created_at: "2026-12-09T10:00:00Z",
  inbox_item_id: "inbox:review:w",
  execution_mode: "core_action",
  decide_by: "2026-12-10T12:00:00Z",
  options: [
    {
      label: "Retire loop",
      action: "retire_loop",
      outcome: "resolved",
      recommended: false,
      description: "End monitoring for each listed loop.",
    },
    {
      label: "Snooze 7d",
      action: "snooze_loop",
      outcome: "acknowledged",
      recommended: true,
      why: "It usually recovers after the weekly deploy.",
    },
    {
      label: "Hand off to agent",
      action: "handoff_loop",
      outcome: "answered",
      recommended: false,
      consequence: "The agent owns the loop from now on.",
    },
  ],
  proposals: ["Retire loop", "Snooze 7d", "Hand off to agent"],
  loop_facts: [
    {
      card_ref: "card:sweep",
      title: "Nightly sweep",
      cadence: { every_seconds: 86400 },
      stop_rule: "Stop after 3 empty runs",
      last_run_at: "2026-12-07T10:00:00Z",
      last_run_age: "48h0m0s ago",
      assignee: {
        actor_id: "codex",
        display: "codex",
        host_display: "build-01",
      },
    },
  ],
  blocks: [{ ref: "card:release", title: "Ship the December release" }],
  blocks_count: 2,
  refs: ["card:sweep", "doc:runbook", "ruling:R-20261201-01", "thread:x"],
  links: [{ label: "doc:runbook", kind: "doc", ref: "doc:runbook" }],
  review_links: [{ label: "Dashboard", url: "https://example.com/d" }],
};

const THREAD = {
  thread_id: "t-w",
  subject: "Loop health",
  mailbox: "inbox",
  owner_agent: SYSTEM,
  subject_ref: "card:sweep",
};

function mount(entry, { agents = [claude, codex], props = {} } = {}) {
  const h = inboxHarness({ agents });
  const key = h.show(THREAD, { entries: [entry] });
  const view = render(DecisionBlock, {
    props: { entry, rowKey: key, now: NOW, subject: THREAD.subject, ...props },
    context: h.context,
  });
  return { ...h, key, view };
}

afterEach(() => cleanup());

describe("DecisionBlock", () => {
  it("keeps the situation visible and starts distinct Markdown details collapsed", async () => {
    const { view } = mount({ ...WATCHER, details: "Check the **report**." });
    const details = view.container.querySelector("details.ask-details");
    expect(details.open).toBe(false);
    expect(details.contains(view.getByText("nightly sweep"))).toBe(false);
    await fireEvent.click(within(details).getByText("Details"));
    expect(details.open).toBe(true);
    expect(within(details).getByText("report").tagName).toBe("STRONG");
  });

  it("omits details that repeat the trimmed situation", () => {
    const { view } = mount({ ...WATCHER, details: `  ${WATCHER.situation}\n` });
    expect(view.container.querySelector(".ask-details")).toBeNull();
    expect(view.getAllByText("nightly sweep")).toHaveLength(1);
  });

  it("shows details inline for legacy asks with no situation", () => {
    const { view } = mount({
      ...WATCHER,
      situation: "  ",
      details: "Read **this** first.",
    });
    expect(view.container.querySelector(".ask-details")).toBeNull();
    expect(view.getByText("this").closest(".prose")).toBeTruthy();
  });

  it("renders typed options with the recommendation's why and consequences", () => {
    const { view } = mount(WATCHER);
    const group = view.getByRole("radiogroup", { name: "Options" });
    const radios = within(group).getAllByRole("radio");
    expect(radios.map((r) => r.dataset.optionAction)).toEqual([
      "retire_loop",
      "snooze_loop",
      "handoff_loop",
    ]);
    expect(radios[1].textContent).toContain("Recommended");
    expect(view.container.querySelector("[data-option-why]").textContent).toBe(
      "It usually recovers after the weekly deploy.",
    );
    expect(
      view.container.querySelector("[data-option-consequence]").textContent,
    ).toContain("The agent owns the loop from now on.");
  });

  it("walks the options with the arrow keys, wrapping at the ends", async () => {
    const { view } = mount(WATCHER);
    const radios = view.getAllByRole("radio");
    radios[0].focus();
    await fireEvent.keyDown(radios[0], { key: "ArrowDown" });
    expect(document.activeElement).toBe(radios[1]);
    await fireEvent.keyDown(radios[1], { key: "ArrowUp" });
    await fireEvent.keyDown(radios[0], { key: "ArrowUp" });
    expect(document.activeElement).toBe(radios[2]);
    // A browser shortcut on the same key is left alone.
    await fireEvent.keyDown(radios[2], { key: "ArrowLeft", metaKey: true });
    expect(document.activeElement).toBe(radios[2]);
  });

  it("says a Core action executes directly, never that it wakes an agent", () => {
    const { view } = mount(WATCHER);
    expect(
      view.container.querySelector("[data-core-action-hint]").textContent,
    ).toContain("Executed directly — moves to Done");
    expect(view.container.textContent).not.toMatch(/Sending to|wakes/i);
  });

  it("renders context, loop facts, blocks and typed ref chips as links", () => {
    const { view } = mount(WATCHER);
    expect(
      view.container.querySelector("[data-ask-impact]").textContent,
    ).toContain("Stale dashboards for the team.");
    expect(view.getByText("nightly sweep").tagName).toBe("STRONG");
    const fact = view.container.querySelector("[data-loop-fact='card:sweep']");
    expect(
      within(fact).getByRole("link", { name: "Nightly sweep" }),
    ).toHaveProperty("href", expect.stringContaining("/r/card%3Asweep"));
    expect(fact.textContent).toContain("every 1d");
    expect(fact.textContent).toContain("Stop after 3 empty runs");
    expect(fact.textContent).toContain("codex on build-01");
    expect(
      fact.querySelector("[data-loop-last-run]").getAttribute("title"),
    ).toBeTruthy();

    const blocks = view.container.querySelector("[data-ask-blocks]");
    expect(
      within(blocks).getByRole("link", { name: /Ship the December release/ }),
    ).toHaveProperty("href", expect.stringContaining("/r/card%3Arelease"));
    expect(blocks.textContent).toContain("+1 you can’t see");

    const refs = view.container.querySelector("[data-ask-refs]");
    const kinds = [...refs.querySelectorAll("[data-ref-kind]")].map(
      (a) => a.dataset.refKind,
    );
    // The loop card is drawn as its fact; thread refs are not chips.
    expect(kinds).toEqual(["doc", "ruling"]);
    expect(
      within(view.container.querySelector("[data-ask-review-links]")).getByRole(
        "link",
        { name: "Dashboard" },
      ),
    ).toHaveProperty("target", "_blank");
    expect(view.container.querySelector("[data-ask-decide-by]")).toBeTruthy();
  });

  it("opens the hand-off picker with the fallback agent preselected and sends handoff_actor_id", async () => {
    const { view, actions, store, key } = mount(WATCHER);
    await fireEvent.click(
      view.getByRole("radio", { name: /Hand off to agent/ }),
    );
    expect(store.handoffAsk).toBe("ask-w");
    const picker = await view.findByRole("radiogroup", { name: "Hand off to" });
    // codex is the loop's assignee: the deterministic fallback.
    expect(within(picker).getByRole("radio", { name: /codex/ })).toHaveProperty(
      "checked",
      true,
    );
    await fireEvent.click(
      within(picker).getByRole("radio", { name: /claude/ }),
    );
    await fireEvent.click(
      view.container.querySelector("[data-handoff-confirm]"),
    );
    const last = actions.pick.mock.calls.at(-1);
    expect(last[0]).toBe(key);
    expect(last[2]).toBe(2);
    expect(last[5]).toEqual({
      handoffActorId: claude.id,
      handoffName: "claude",
    });
    expect(store.picks["ask-w"]).toBe(2);
    store.dispose();
  });

  it("says before the click when no live agent will follow through", () => {
    const ask = {
      id: "ask-o",
      kind: "proposal",
      status: "open",
      title: "Merge?",
      inbox_item_id: "i-o",
      actor: { id: "actor:claude", display: "claude", kind: "agent" },
      proposals: [{ label: "Merge", recommended: true }, { label: "Hold" }],
    };
    const offline = mount(ask, {
      props: { owner: { ...claude, wake_state: "offline" } },
    }).view;
    const note = offline.container.querySelector(
      '[data-follow-through="offline"]',
    );
    expect(note.textContent).toContain(
      "No live agent connected — answering records your decision only",
    );
    // The notice sits above the buttons, so it is read before the pick.
    const options = offline.container.querySelector(".decision-options");
    expect(
      note.compareDocumentPosition(options) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    cleanup();
    const later = mount(ask, {
      props: { owner: { ...claude, wake_state: "answer_only" } },
    }).view;
    expect(
      later.container.querySelector('[data-follow-through="answer_only"]')
        .textContent,
    ).toContain("claude reads it on its next check-in");
    cleanup();
    const live = mount(ask, { props: { owner: claude } }).view;
    expect(live.container.querySelector("[data-follow-through]")).toBeNull();
  });

  it("falls back to legacy proposals", () => {
    const { view } = mount({
      id: "ask-l",
      kind: "proposal",
      status: "open",
      title: "Merge?",
      inbox_item_id: "i-1",
      actor: { id: "actor:claude", display: "claude", kind: "agent" },
      proposals: [{ label: "Merge", recommended: true }, { label: "Hold" }],
      recommendation: "Merge",
      recommendation_why: "Rig is back.",
    });
    const radios = view.getAllByRole("radio");
    const labels = radios.map(
      (r) => r.querySelector(".option-label").firstChild.textContent,
    );
    expect(labels).toEqual(["Merge", "Hold"]);
    expect(view.container.querySelector("[data-core-action-hint]")).toBeNull();
    expect(view.container.querySelector("[data-option-why]").textContent).toBe(
      "Rig is back.",
    );
  });

  it("shows a recommendation no option carries as a callout", () => {
    const { view } = mount({
      id: "ask-r",
      kind: "proposal",
      status: "open",
      title: "Pick a region",
      inbox_item_id: "i-2",
      options: [
        {
          label: "eu",
          action: "answer",
          outcome: "answered",
          recommended: false,
        },
      ],
      recommendation: { action: "Wait a week", why: "Prices drop." },
    });
    expect(
      view.container.querySelector("[data-ask-recommendation]").textContent,
    ).toContain("Recommended: Wait a week");
  });

  it("shows why a proposal was withdrawn", () => {
    const { view } = mount({
      ...WATCHER,
      id: "ask-x",
      status: "withdrawn",
      meta: { reason: "The loop recovered on its own." },
    });
    expect(
      view.container.querySelector("[data-withdrawn-reason]").textContent,
    ).toContain("The loop recovered on its own.");
    for (const radio of view.getAllByRole("radio"))
      expect(radio).toHaveProperty("disabled", true);
  });

  it("marks the chosen option of a decided ask", () => {
    const { view, key } = mount(
      { ...WATCHER, status: "answered" },
      { props: { decision: { chosen_text: "Snooze 7d" } } },
    );
    expect(key).toBe(KEY("t-w"));
    expect(
      view
        .getByRole("radio", { name: /Snooze 7d/ })
        .getAttribute("aria-checked"),
    ).toBe("true");
    expect(view.container.querySelector("[data-core-action-hint]")).toBeNull();
    expect(view.container.querySelector("[data-option-why]")).toBeNull();
  });
});
