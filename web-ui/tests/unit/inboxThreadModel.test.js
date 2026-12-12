import { describe, expect, it } from "vitest";
import {
  agentChoiceLabel,
  cutIndex,
  lastHumanMessage,
  repeatsLastReply,
  stripLeadEcho,
  deadlineCue,
  deliveredCopy,
  filtersOn,
  initials,
  isOpenProposal,
  matchesThread,
  mentionQuery,
  mentionedAgentIds,
  nextRowKey,
  normalizeCounts,
  normalizeMailbox,
  presenceOf,
  proposalOptions,
  proposalVerb,
  relTime,
  rowCue,
  rowKey,
  rowMeta,
  sameTurn,
  snoozePresets,
  sortThreads,
  splitRowKey,
  stakesItems,
  stripSubjectEcho,
  sumCounts,
  timelineFold,
  waitState,
  wakeFailureText,
} from "../../src/lib/inboxThreadModel.js";

const NOW = Date.parse("2026-12-07T15:00:00Z");
const iso = (minutesAgo) => new Date(NOW - minutesAgo * 60_000).toISOString();
const claude = {
  id: "actor:claude",
  display: "claude",
  host: "dev-box",
  wake_state: "online",
  active_run: null,
};
const deepseek = {
  id: "actor:deepseek",
  display: "deepseek",
  host: "m1",
  wake_state: "offline",
  active_run: null,
};
const hermes = {
  id: "actor:hermes",
  display: "hermes",
  host: "m4",
  wake_state: "answer_only",
  active_run: null,
};
const human = { id: "actor:me", display: "me", kind: "human" };
const agent = (a) => ({ ...a, kind: "agent" });

describe("turn grammar", () => {
  it("shows a live dot and elapsed time while the agent runs", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: {
          state: "running",
          started_at: iso(2),
          wake_status: "claimed",
        },
      },
      NOW,
    );
    expect(w).toMatchObject({ dot: "is-live", row: "working 2m", tone: "ok" });
    expect(w.head).toBe("claude is working");
  });

  it("never claims an unattributed active run is working on this thread", () => {
    const w = waitState(
      { owner_agent: { ...claude, active_run: { started_at: iso(1) } } },
      NOW,
    );
    expect(w).toMatchObject({
      dot: "is-ring",
      row: "busy elsewhere",
      elsewhere: true,
    });
  });

  it("marks queued work behind an offline bridge as danger", () => {
    const w = waitState(
      {
        owner_agent: deepseek,
        delivery: { state: "queued", target_host: "m1" },
      },
      NOW,
    );
    expect(w).toMatchObject({
      dot: "is-danger",
      row: "queued · offline",
      tone: "danger",
    });
    expect(w.head).toBe("Queued until m1 reconnects");
  });

  it("keeps a queued check-in agent neutral, not offline", () => {
    const w = waitState(
      {
        owner_agent: hermes,
        delivery: {
          state: "queued",
          target_host: "m4",
          reason:
            "Agent is not wakeable now; it reads the thread on its next run.",
        },
      },
      NOW,
    );
    expect(w).toMatchObject({
      dot: "is-ring",
      row: "reads on check-in",
      tone: "",
    });
    expect(w.head).toBe(
      "Agent is not wakeable now; it reads the thread on its next run.",
    );
    expect(waitState({ owner_agent: hermes }, NOW).head).toBe(
      "Delivered — reads on next check-in",
    );
  });

  it("reserves danger for a truly offline agent", () => {
    expect(
      waitState({ owner_agent: deepseek, delivery: { state: "offline" } }, NOW)
        .tone,
    ).toBe("danger");
    expect(waitState({ owner_agent: deepseek }, NOW).row).toBe(
      "queued · offline",
    );
    // Queued for an unknown owner is not an alarm either.
    expect(
      waitState({ owner_agent: claude, delivery: { state: "queued" } }, NOW),
    ).toMatchObject({ dot: "is-ring", row: "queued", tone: "" });
  });

  it("says check-in agents answer later and delivered otherwise", () => {
    expect(waitState({ owner_agent: hermes }, NOW).row).toBe(
      "reads on check-in",
    );
    expect(
      waitState({ owner_agent: claude, delivery: { state: "delivered" } }, NOW),
    ).toMatchObject({
      dot: "is-ring",
      row: "delivered",
    });
    expect(
      waitState({ owner_agent: claude, delivery: { state: "failed" } }, NOW)
        .row,
    ).toBe("didn't pick up");
  });
});

describe("row cues", () => {
  it("picks the single highest-priority cue", () => {
    expect(
      rowCue({ owner_agent: deepseek, stakes: { irreversible: true } }, NOW),
    ).toEqual({
      text: "bridge offline",
      tone: "danger",
    });
    expect(
      rowCue(
        {
          owner_agent: claude,
          decide_by: iso(120),
          stakes: { irreversible: true },
        },
        NOW,
      ),
    ).toEqual({
      text: "overdue 2h 0m",
      tone: "danger",
    });
    expect(
      rowCue(
        {
          owner_agent: claude,
          stakes: { irreversible: true, cost: "+$180/mo" },
        },
        NOW,
      ).text,
    ).toBe("irreversible");
    expect(
      rowCue({ owner_agent: claude, stakes: { cost: "+$180/mo" } }, NOW),
    ).toEqual({
      text: "+$180/mo",
      tone: "warn",
    });
    expect(
      rowCue({ owner_agent: claude, has_open_proposal: true }, NOW).text,
    ).toBe("needs a decision");
    expect(rowCue({ owner_agent: claude, blocks_count: 3 }, NOW)).toEqual({
      text: "blocks 3",
      tone: "warn",
    });
    expect(rowCue({ owner_agent: claude }, NOW)).toBeNull();
  });

  it("warns when a deadline is under a day away", () => {
    const soon = deadlineCue(new Date(NOW + 3 * 3600_000).toISOString(), NOW);
    expect(soon.tone).toBe("warn");
    expect(soon.text.startsWith("due ")).toBe(true);
    expect(deadlineCue("", NOW)).toBeNull();
  });

  it("describes each mailbox in its own words", () => {
    expect(
      rowMeta({ mailbox: "inbox", unread: true, owner_agent: claude }, NOW),
    ).toEqual({
      text: "",
      tone: "",
      dot: "is-accent",
    });
    expect(
      rowMeta(
        {
          mailbox: "waiting",
          owner_agent: claude,
          delivery: { state: "delivered" },
        },
        NOW,
      ).dot,
    ).toBe("is-ring");
    expect(rowMeta({ mailbox: "done" }, NOW).text).toBe("resolved");
    expect(rowMeta({ mailbox: "snoozed", snoozed_until: "" }, NOW).text).toBe(
      "snoozed",
    );
    expect(
      rowMeta(
        { mailbox: "snoozed", snoozed_until: iso(-60) },
        NOW,
      ).text.startsWith("until "),
    ).toBe(true);
  });
});

describe("timeline fold", () => {
  const entries = [
    { id: "m1", kind: "message", actor: agent(claude), created_at: iso(60) },
    {
      id: "p1",
      kind: "proposal",
      actor: agent(claude),
      created_at: iso(59),
      superseded_by: "p2",
    },
    { id: "m2", kind: "message", actor: human, created_at: iso(50) },
    { id: "s1", kind: "system", subtype: "started", created_at: iso(49) },
    { id: "m3", kind: "message", actor: agent(claude), created_at: iso(10) },
    {
      id: "p2",
      kind: "proposal",
      actor: agent(claude),
      created_at: iso(10),
      status: "open",
      revision: 2,
    },
  ];

  it("starts the reader at the agent message leading to the open proposal", () => {
    expect(cutIndex(entries)).toBe(4);
    expect(timelineFold(entries, false)).toEqual({
      collapsible: true,
      hidden: 3,
      start: 4,
    });
    expect(timelineFold(entries, true).start).toBe(0);
  });

  it("never folds a short thread", () => {
    expect(timelineFold(entries.slice(4), false)).toEqual({
      collapsible: false,
      hidden: 0,
      start: 0,
    });
  });

  it("treats a message and the proposal right after it as one turn", () => {
    expect(sameTurn(entries[4], entries[5])).toBe(true);
    expect(sameTurn(entries[0], entries[1])).toBe(false);
    expect(sameTurn(entries[2], entries[5])).toBe(false);
  });

  it("names the proposal verb", () => {
    expect(proposalVerb(entries[1])).toBe("proposed");
    expect(proposalVerb(entries[5])).toBe("revised the proposal");
    expect(proposalVerb({ kind: "proposal", status: "open" })).toBe(
      "needs your call",
    );
    expect(isOpenProposal({ kind: "proposal", status: "answered" })).toBe(
      false,
    );
  });
});

describe("proposal options", () => {
  it("reads labelled options and marks the recommendation", () => {
    const options = proposalOptions({
      recommendation: "Ship to 5%",
      proposals: [{ label: "Ship to 5%", detail: "Ramp later" }, "Hold"],
    });
    expect(options).toEqual([
      { label: "Ship to 5%", detail: "Ramp later", recommended: true },
      { label: "Hold", detail: "", recommended: false },
    ]);
  });

  it("builds options from a recommendation and alternatives", () => {
    const options = proposalOptions({
      recommendation: { text: "Approve" },
      alternatives: ["Decline"],
    });
    expect(options.map((o) => [o.label, o.recommended])).toEqual([
      ["Approve", true],
      ["Decline", false],
    ]);
  });

  it("lists stakes with tone", () => {
    expect(stakesItems({ irreversible: true, cost: "$44.94" })).toEqual([
      { text: "Irreversible", tone: "danger" },
      { text: "$44.94", tone: "warn" },
    ]);
    expect(stakesItems(null)).toEqual([]);
  });
});

describe("list helpers", () => {
  const rows = [
    {
      key: "a",
      thread_id: "a",
      mailbox: "inbox",
      subject: "BLE floor",
      unread: true,
      owner_agent: claude,
      last_activity_at: iso(5),
    },
    {
      key: "b",
      thread_id: "b",
      mailbox: "waiting",
      subject: "ClickHouse tier",
      owner_agent: deepseek,
      last_activity_at: iso(1),
    },
    {
      key: "c",
      thread_id: "c",
      mailbox: "inbox",
      subject: "Renew domain",
      has_open_proposal: true,
      owner_agent: hermes,
      last_activity_at: iso(30),
    },
  ];

  it("sorts newest first and filters locally", () => {
    expect(sortThreads(rows).map((r) => r.key)).toEqual(["b", "a", "c"]);
    expect(
      rows.filter((r) => matchesThread(r, { q: "click" })).map((r) => r.key),
    ).toEqual(["b"]);
    expect(
      rows.filter((r) => matchesThread(r, { q: "CLAUDE" })).map((r) => r.key),
    ).toEqual(["a"]);
    expect(
      rows
        .filter((r) => matchesThread(r, { filters: { unread: true } }))
        .map((r) => r.key),
    ).toEqual(["a"]);
    expect(
      rows
        .filter((r) => matchesThread(r, { filters: { proposal: true } }))
        .map((r) => r.key),
    ).toEqual(["c"]);
    expect(
      rows
        .filter((r) => matchesThread(r, { filters: { blocked: true } }))
        .map((r) => r.key),
    ).toEqual(["b"]);
    expect(filtersOn({ unread: false })).toBe(false);
  });

  it("finds the next row still in the mailbox, wrapping once", () => {
    const list = sortThreads(rows);
    expect(nextRowKey(list, "a", "inbox")).toBe("c");
    expect(nextRowKey(list, "c", "inbox")).toBe("a");
    expect(nextRowKey([rows[0]], "a", "inbox")).toBe("");
  });

  it("round-trips composite row keys", () => {
    const key = rowKey("acme/omi", "thread_1");
    expect(key).toBe("acme/omi|thread_1");
    expect(splitRowKey(key)).toEqual({
      workspaceKey: "acme/omi",
      threadId: "thread_1",
    });
    expect(splitRowKey("bare")).toEqual({ workspaceKey: "", threadId: "bare" });
  });

  it("normalizes and sums counts", () => {
    expect(normalizeCounts({ inbox: 2, waiting: -1, done: "3" })).toEqual({
      inbox: 2,
      waiting: 0,
      snoozed: 0,
      done: 3,
      waiting_active: 0,
    });
    expect(
      sumCounts([{ inbox: 2, waiting_active: 1 }, { inbox: 1 }]).inbox,
    ).toBe(3);
    expect(normalizeMailbox("nope")).toBe("inbox");
  });

  it("formats compact times", () => {
    expect(relTime(iso(0.2), NOW)).toBe("now");
    expect(relTime(iso(5), NOW)).toBe("5m");
    expect(relTime(iso(180), NOW)).toBe("3h");
    expect(relTime(iso(60 * 30), NOW)).toBe("Yesterday");
    expect(relTime("garbage", NOW)).toBe("");
  });
});

describe("recipients and mentions", () => {
  it("maps wake state to presence", () => {
    expect(presenceOf(claude)).toEqual({ dot: "is-accent", label: "online" });
    expect(presenceOf(hermes).dot).toBe("is-ring");
    expect(
      presenceOf({ ...claude, host: "", wake_transport: "webhook" }),
    ).toEqual({ dot: "is-accent", label: "online · webhook" });
    expect(presenceOf({ ...claude, wake_transport: "bridge" }).label).toBe(
      "online",
    );
    // A webhook transport never makes an offline agent look online.
    expect(presenceOf({ ...deepseek, wake_transport: "webhook" }).label).toBe(
      "bridge offline",
    );
    expect(presenceOf(null)).toEqual({
      dot: "is-off",
      label: "bridge offline",
    });
    expect(initials("David Zhang")).toBe("DZ");
  });

  it("finds the @token at the caret", () => {
    expect(mentionQuery("ask @cl", 7)).toEqual({ q: "cl", start: 4 });
    expect(mentionQuery("email@x", 7)).toBeNull();
    expect(mentionQuery("@", 1)).toEqual({ q: "", start: 0 });
  });

  it("lists mentioned agents except the recipient", () => {
    const agents = [claude, deepseek, hermes];
    expect(
      mentionedAgentIds("@claude and @Hermes, please", agents, "actor:claude"),
    ).toEqual(["actor:hermes"]);
    expect(mentionedAgentIds("no mentions", agents)).toEqual([]);
  });

  it("reads inserted handles and the legacy full display", () => {
    const roster = [
      { id: "a", display: "claude on m1", host: "m1" },
      { id: "b", display: "claude on m4", host: "m4" },
      { id: "c", display: "hermes on m1", host: "m1" },
    ];
    expect(mentionedAgentIds("ask @claude.m4 please", roster)).toEqual(["b"]);
    expect(mentionedAgentIds("@hermes, thoughts?", roster)).toEqual(["c"]);
    // A bare name that repeats across hosts names nobody in particular.
    expect(mentionedAgentIds("@claude", roster)).toEqual([]);
    // Drafts written before handles still resolve.
    expect(mentionedAgentIds("cc @claude on m1 here", roster)).toEqual(["a"]);
    expect(mentionQuery("hi @claude.m", 12)).toEqual({
      q: "claude.m",
      start: 3,
    });
  });

  it("confirms delivery honestly", () => {
    expect(deliveredCopy(claude)).toEqual({
      text: "Sent to claude on dev-box. Moved to Waiting.",
      tone: "",
    });
    expect(deliveredCopy(deepseek).tone).toBe("warn");
    expect(deliveredCopy(hermes).text).toContain("next check-in");
  });
});

describe("snooze presets", () => {
  it("offers later today, tomorrow morning and next Monday", () => {
    const monday = new Date(2026, 11, 7, 10, 0).getTime();
    const presets = snoozePresets(monday);
    expect(presets.map((p) => p.id)).toEqual(["later", "tomorrow", "week"]);
    const later = new Date(presets[0].until);
    expect(later.getDate()).toBe(7);
    const tomorrow = new Date(presets[1].until);
    expect([tomorrow.getDate(), tomorrow.getHours()]).toEqual([8, 9]);
    const week = new Date(presets[2].until);
    expect([week.getDay(), week.getDate()]).toEqual([1, 14]);
  });

  it("moves 'later today' past the evening when it is already late", () => {
    const late = new Date(2026, 11, 7, 17, 30).getTime();
    expect(Date.parse(snoozePresets(late)[0].until) - late).toBe(3 * 3600_000);
  });
});

describe("stripSubjectEcho", () => {
  const subject = "Approve or reject the color change in pull request";
  it("drops an opening heading or bold line that repeats the subject", () => {
    expect(stripSubjectEcho(`## ${subject}\n\nDetails here.`, subject)).toBe(
      "Details here.",
    );
    expect(
      stripSubjectEcho(
        `**Approve or reject the color change in pull request.**\nBody`,
        subject,
      ),
    ).toBe("Body");
  });
  it("keeps everything else", () => {
    expect(stripSubjectEcho("## Context\n\nBody", subject)).toBe(
      "## Context\n\nBody",
    );
    expect(stripSubjectEcho(`${subject}\nBody`, subject)).toBe(
      `${subject}\nBody`,
    );
    expect(stripSubjectEcho("Body", "")).toBe("Body");
  });
});

describe("waitState wake lifecycle", () => {
  it("downgrades a running wake past stale_at to stalled with Retry", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: {
          state: "running",
          started_at: iso(50),
          stale_at: iso(5),
          wake_status: "claimed",
        },
      },
      NOW,
    );
    expect(w).toMatchObject({
      dot: "is-danger",
      row: "no result from host",
      retry: "Retry",
    });
  });

  it("keeps a claimed wake running before stale_at", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: { state: "running", started_at: iso(3), stale_at: iso(-42) },
      },
      NOW,
    );
    expect(w).toMatchObject({ dot: "is-live", row: "working 3m" });
  });

  it("offers Nudge when the agent finished without replying", () => {
    const w = waitState(
      { owner_agent: claude, delivery: { state: "idle", retryable: true } },
      NOW,
    );
    expect(w).toMatchObject({
      row: "finished without replying",
      retry: "Nudge",
    });
  });

  it("maps failure codes to human text with Retry", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: {
          state: "failed",
          failure_reason: "runtime_unavailable",
          retryable: true,
        },
      },
      NOW,
    );
    expect(w).toMatchObject({
      head: "claude didn't pick up your reply",
      reason: "the agent runtime could not start",
      code: "runtime_unavailable",
      saved: true,
      retry: "Retry wake",
      retryHint: "Wakes claude on dev-box again. Doesn't re-post your message.",
    });
    expect(wakeFailureText("something_else")).toBe("something_else");
  });

  it("shows Waking for a requested wake with an online owner", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: { state: "delivered", wake_status: "requested" },
      },
      NOW,
    );
    expect(w).toMatchObject({ waking: true, row: "waking" });
  });
});

describe("failed wake copy", () => {
  const failed = (delivery) =>
    waitState(
      { owner_agent: claude, delivery: { state: "failed", ...delivery } },
      NOW,
    );

  it("says the reply is saved and only offers Retry wake when retryable", () => {
    const w = failed({ failure_reason: "runtime_failed" });
    expect(w.saved).toBe(true);
    expect(w.retry).toBeUndefined();
    expect(w.retryHint).toContain("Doesn't re-post");
  });

  it("names a runtime sign-in failure in plain words", () => {
    const w = failed({
      failure_reason: "runtime_auth_failed",
      target_host: "box-b",
      retryable: true,
      finished_at: "2026-12-07T14:58:00Z",
    });
    expect(w).toMatchObject({
      head: "claude on box-b needs sign-in",
      row: "needs sign-in",
      code: "runtime_auth_failed",
      host: "box-b",
      failedAt: "2026-12-07T14:58:00Z",
    });
    expect(wakeFailureText("runtime_auth_failed")).toBe(
      "its runtime needs to sign in again",
    );
    expect(wakeFailureText("runtime_config_failed")).toBe(
      "the host bridge runtime configuration failed",
    );
  });
});

describe("agentChoiceLabel", () => {
  const here = { id: "actor:claude-a", display: "claude", host: "box-a" };
  const there = { id: "actor:claude-b", display: "claude", host: "box-b" };
  const codex = { id: "actor:codex", display: "codex", host: "box-b" };

  it("adds the host when the name matches the current recipient", () => {
    expect(agentChoiceLabel(there, here)).toBe("claude on box-b");
  });

  it("adds the host when another roster agent shares the name", () => {
    expect(agentChoiceLabel(there, codex, [here, there, codex])).toBe(
      "claude on box-b",
    );
  });

  it("uses the compact host label for a long slug", () => {
    const studio = {
      id: "actor:claude-s",
      display: "claude",
      host: "davidmacsudiom1s-mac-studio",
    };
    expect(agentChoiceLabel(studio, here)).toBe("claude on mac-studio");
  });

  it("keeps a unique name bare", () => {
    expect(agentChoiceLabel(codex, here, [here, codex])).toBe("codex");
  });
});

describe("repeatsLastReply", () => {
  const entries = [
    { id: "m1", kind: "message", actor: { kind: "human" }, body: "Ship it" },
    { id: "m2", kind: "message", actor: { kind: "agent" }, body: "On it" },
    { id: "m3", kind: "message", actor: { kind: "human" }, body: " Go now " },
    { id: "p1", kind: "proposal", actor: { kind: "agent" } },
  ];

  it("finds the reader's last persisted message", () => {
    expect(lastHumanMessage(entries)?.id).toBe("m3");
    expect(lastHumanMessage([])).toBeNull();
  });

  it("matches only the last reply, trimmed", () => {
    expect(repeatsLastReply("Go now\n", entries)?.id).toBe("m3");
    expect(repeatsLastReply("Ship it", entries)).toBeNull();
    expect(repeatsLastReply("Go now, please", entries)).toBeNull();
    expect(repeatsLastReply("   ", entries)).toBeNull();
  });

  it("resets once an agent replies in between", () => {
    const withAgentReply = [
      ...entries,
      { id: "m4", kind: "message", actor: { kind: "agent" }, body: "Done" },
    ];
    expect(repeatsLastReply("Go now", withAgentReply)).toBeNull();
  });
});

describe("stripLeadEcho", () => {
  const subject =
    "Adopt the weekly release train for the web app and retire ad hoc tags.";

  it("drops an opening paragraph that repeats the subject", () => {
    expect(stripLeadEcho(`${subject}\n\nWhy: tags drift.`, subject)).toBe(
      "Why: tags drift.",
    );
  });

  it("keeps what follows a long subject in the same paragraph", () => {
    expect(
      stripLeadEcho(`${subject} Owners sign off on Fridays.\n\nMore.`, subject),
    ).toBe("Owners sign off on Fridays.\n\nMore.");
    expect(
      stripLeadEcho(
        `\n\n${subject} Owners sign off on Fridays.\n\nMore.`,
        subject,
      ),
    ).toBe("Owners sign off on Fridays.\n\nMore.");
  });

  it("does not cut mid-word when a long subject is followed by an apostrophe or hyphen", () => {
    const teamSubject =
      "Adopt the weekly release train for the core platform infrastructure team";
    const possessive = `${teamSubject}'s schedule starts Monday.\n\nMore.`;
    expect(stripLeadEcho(possessive, teamSubject)).toBe(possessive);
    const hyphenated = `${teamSubject}-wide rollout starts Monday.\n\nMore.`;
    expect(stripLeadEcho(hyphenated, teamSubject)).toBe(hyphenated);
    expect(
      stripLeadEcho(`${teamSubject}, as discussed.\n\nMore.`, teamSubject),
    ).toBe("as discussed.\n\nMore.");
  });

  it("leaves prose alone when it does not repeat the subject", () => {
    const prose = "Something else entirely.\n\nMore.";
    expect(stripLeadEcho(prose, subject)).toBe(prose);
    expect(stripLeadEcho(prose, "")).toBe(prose);
  });

  it("keeps the body whole when the title is long enough to be clamped", () => {
    const long = `${subject} ${subject}`;
    expect(stripLeadEcho(`${long}\n\nMore.`, long)).toBe(`${long}\n\nMore.`);
  });
});
