import { describe, expect, it } from "vitest";

import {
  askContext,
  blockList,
  cadenceLabel,
  coreActionCopy,
  decideBody,
  decisionOptions,
  isCoreAction,
  loopFacts,
  otherPaths,
  recommendationOf,
  refChips,
  reviewLinks,
  subjectCrumb,
  withdrawnReason,
} from "../../src/lib/inboxDecisionModel.js";

const WATCHER = {
  id: "ev-1",
  kind: "proposal",
  inbox_item_id: "inbox:review:1",
  execution_mode: "core_action",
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
      description: "Pause health alerts for seven days.",
    },
    {
      label: "Hand off to agent",
      action: "handoff_loop",
      outcome: "answered",
      recommended: false,
    },
  ],
  proposals: ["Retire loop", "Snooze 7d", "Hand off to agent"],
};

const AGENT_ASK = {
  id: "ev-2",
  kind: "proposal",
  inbox_item_id: "inbox:review:2",
  execution_mode: "agent_wake",
  recommendation: { action: "Merge", why: "Rig 4 is back in spec." },
  alternatives: [
    { action: "Hold", consequence: "The release slips a day." },
    { action: "Ask QA", consequence: "QA reruns the suite." },
  ],
  options: [
    {
      label: "Merge",
      action: "answer",
      outcome: "answered",
      recommended: true,
    },
    {
      label: "Hold",
      action: "answer",
      outcome: "answered",
      recommended: false,
    },
  ],
};

describe("decisionOptions", () => {
  it("reads typed options in core's order", () => {
    const options = decisionOptions(WATCHER);
    expect(options.map((o) => [o.index, o.action, o.outcome])).toEqual([
      [0, "retire_loop", "resolved"],
      [1, "snooze_loop", "acknowledged"],
      [2, "handoff_loop", "answered"],
    ]);
    expect(options[1]).toMatchObject({
      recommended: true,
      detail: "Pause health alerts for seven days.",
    });
  });

  it("attaches the recommendation's why and each alternative's consequence", () => {
    const [merge, hold] = decisionOptions(AGENT_ASK);
    expect(merge.why).toBe("Rig 4 is back in spec.");
    expect(hold.consequence).toBe("The release slips a day.");
    expect(otherPaths(AGENT_ASK).map((p) => p.action)).toEqual(["Ask QA"]);
  });

  it("falls back to legacy proposal labels", () => {
    const options = decisionOptions({
      proposals: [{ label: "Merge", recommended: true }, "Hold"],
    });
    expect(options).toEqual([
      expect.objectContaining({
        index: 0,
        label: "Merge",
        action: "",
        outcome: "answered",
        recommended: true,
      }),
      expect.objectContaining({ index: 1, label: "Hold", action: "" }),
    ]);
  });

  it("reads a legacy string recommendation", () => {
    expect(
      recommendationOf({ recommendation: "Ship", recommendation_why: "Safe" }),
    ).toEqual({
      action: "Ship",
      why: "Safe",
    });
  });
});

describe("decideBody", () => {
  it("sends the typed action and outcome without a wake target for Core actions", () => {
    const [, snooze] = decisionOptions(WATCHER);
    const body = decideBody(WATCHER, snooze, {
      note: "",
      toActorId: "system",
      requestKey: "k1",
    });
    expect(body).toEqual({
      inbox_item_id: "inbox:review:1",
      proposal_index: 1,
      response_text: "Snooze 7d",
      outcome: "acknowledged",
      action: "snooze_loop",
      note: "",
      request_key: "k1",
    });
    expect(body).not.toHaveProperty("to_actor_id");
    expect(body).not.toHaveProperty("notify_mode");
  });

  it("carries handoff_actor_id for a hand-off", () => {
    const handoff = decisionOptions(WATCHER)[2];
    expect(
      decideBody(WATCHER, handoff, {
        handoffActorId: "actor:codex",
        requestKey: "k2",
      }),
    ).toMatchObject({
      action: "handoff_loop",
      proposal_index: 2,
      outcome: "answered",
      handoff_actor_id: "codex",
    });
  });

  it("wakes the recipient for an agent ask", () => {
    const [merge] = decisionOptions(AGENT_ASK);
    expect(
      decideBody(AGENT_ASK, merge, {
        note: "Go",
        toActorId: "actor:claude",
        requestKey: "k3",
      }),
    ).toMatchObject({
      action: "answer",
      outcome: "answered",
      to_actor_id: "actor:claude",
      notify_mode: "original",
      note: "Go",
    });
  });

  it("omits action for a legacy option", () => {
    const [legacy] = decisionOptions({ proposals: ["Ship"] });
    expect(decideBody({}, legacy, { requestKey: "k" })).not.toHaveProperty(
      "action",
    );
  });
});

describe("ask presentation", () => {
  it("knows the execution mode", () => {
    expect(isCoreAction(WATCHER)).toBe(true);
    expect(isCoreAction(AGENT_ASK)).toBe(false);
  });

  it("collects the context in reading order", () => {
    expect(
      askContext({
        situation: "Rig drifted",
        impact: "Release slips",
        if_no_answer: "Hold",
        decide_by: "2026-12-10T00:00:00Z",
        stakes: { irreversible: true },
      }),
    ).toMatchObject({
      situation: "Rig drifted",
      impact: "Release slips",
      ifNoAnswer: "Hold",
      decideBy: "2026-12-10T00:00:00Z",
      stakes: [{ text: "Irreversible", tone: "danger" }],
    });
  });

  it("lists blocks and how many more are hidden", () => {
    expect(
      blockList({
        blocks: [{ ref: "card:a", title: "Ship A" }, "card:b"],
        blocks_count: 4,
      }),
    ).toEqual({
      items: [
        { ref: "card:a", title: "Ship A" },
        { ref: "card:b", title: "" },
      ],
      more: 2,
    });
  });

  it("makes typed ref chips once, skipping blocks and unknown kinds", () => {
    const chips = refChips(
      {
        links: [
          { label: "https://x", url: "https://x" },
          { label: "card:a", kind: "card", ref: "card:a" },
          { label: "doc:spec", kind: "doc", ref: "doc:spec" },
        ],
        refs: ["card:a", "ruling:R-1", "thread:t", "event:e1", "card:b"],
      },
      { skip: ["card:b"], titles: new Map([["card:a", "Ship A"]]) },
    );
    expect(chips.map((c) => [c.ref, c.label, c.title])).toEqual([
      ["card:a", "Card", "Ship A"],
      ["doc:spec", "Doc", "spec"],
      ["ruling:R-1", "Ruling", "R-1"],
      ["event:e1", "Event", "e1"],
    ]);
  });

  it("links only http(s) review links", () => {
    expect(
      reviewLinks({
        review_links: [
          { label: "PR", url: "https://github.com/x/1" },
          { label: "Local", url: "javascript:alert(1)" },
          "https://example.com",
        ],
      }),
    ).toEqual([
      { label: "PR", href: "https://github.com/x/1" },
      { label: "Local", href: "" },
      { label: "https://example.com", href: "https://example.com" },
    ]);
  });

  it("normalizes loop facts", () => {
    const [fact] = loopFacts({
      loop_facts: [
        {
          card_ref: "card:loop",
          title: "Nightly sweep",
          cadence: { every_seconds: 3600, progress_budget_seconds: 604800 },
          stop_rule: "Stop after 3 empty runs",
          last_run_at: "2026-12-08T10:00:00Z",
          last_run_age: "26h0m0s ago",
          assignee: {
            actor_id: "claude",
            display: "claude",
            host_display: "dev",
          },
        },
      ],
    });
    expect(fact).toMatchObject({
      ref: "card:loop",
      cadence: "every 1h · effect budget 7d",
      stopRule: "Stop after 3 empty runs",
      lastRunAge: "26h0m0s ago",
      assignee: { id: "claude", name: "claude", host: "dev" },
      lastRunner: null,
    });
    expect(cadenceLabel({ every_seconds: 90 })).toBe("every 90s");
  });

  it("reads a withdrawn reason only when withdrawn", () => {
    expect(
      withdrawnReason({ status: "withdrawn", meta: { reason: "Fixed" } }),
    ).toBe("Fixed");
    expect(withdrawnReason({ status: "open", meta: { reason: "x" } })).toBe("");
  });

  it("words Core action confirmations", () => {
    expect(
      coreActionCopy({ action: "snooze_loop", label: "Snooze 7d" }),
    ).toEqual({
      holding: "Applying “Snooze 7d”…",
      done: "Health alerts snoozed for 7 days. Moved to Done.",
    });
    expect(
      coreActionCopy({ action: "handoff_loop", label: "Hand off" }, "codex")
        .done,
    ).toBe("Handed off to codex. Moved to Done.");
  });
});

describe("subjectCrumb", () => {
  it("prefers the drawer context", () => {
    expect(
      subjectCrumb(
        { subject_ref: "card:a" },
        { context: { ref: "card:a", title: "Ship A" } },
      ),
    ).toEqual({ ref: "card:a", title: "Ship A" });
  });

  it("falls back to the thread's subject ref and item without context", () => {
    expect(
      subjectCrumb(
        { subject_ref: "card:a", subject_item: { title: "Ship A" } },
        null,
      ),
    ).toEqual({ ref: "card:a", title: "Ship A" });
    expect(subjectCrumb({ subject_ref: "card:abc" }, null)).toEqual({
      ref: "card:abc",
      title: "abc",
    });
  });

  it("falls back to a proposal's subject ref or loop card", () => {
    expect(
      subjectCrumb(
        {},
        {
          entries: [
            {
              kind: "proposal",
              loop_facts: [{ card_ref: "card:loop", title: "Nightly" }],
            },
          ],
        },
      ),
    ).toEqual({ ref: "card:loop", title: "Nightly" });
    expect(subjectCrumb({}, { entries: [] })).toBeNull();
  });
});
