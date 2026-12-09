import { describe, expect, it } from "vitest";

import {
  SILENT_AFTER_MS,
  fallbackHints,
  isActiveAgent,
  isInactiveAgent,
  isSystemActor,
  resolveRecipient,
} from "../../src/lib/inboxRecipientFallback.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const ago = (ms) => new Date(NOW - ms).toISOString();
const DAY = 24 * 60 * 60 * 1000;

const agent = (id, extra = {}) => ({
  id: `actor:${id}`,
  display: id,
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
  host: "dev-box",
  ...extra,
});
const SYSTEM = {
  id: "system",
  display: "System",
  actor_kind: "system",
  lifecycle: "active",
  wake_state: "offline",
};

describe("isSystemActor", () => {
  it("knows System by kind and by every reserved id", () => {
    expect(isSystemActor(SYSTEM)).toBe(true);
    expect(isSystemActor({ id: "actor:system" })).toBe(true);
    expect(isSystemActor({ id: "actor:anx-core" })).toBe(true);
    expect(isSystemActor({ id: "anx-core" })).toBe(true);
    expect(isSystemActor({ id: "x", kind: "system" })).toBe(true);
    expect(isSystemActor(agent("claude"))).toBe(false);
    expect(isSystemActor(null)).toBe(false);
  });
});

describe("isInactiveAgent", () => {
  it("is archived, revoked, or offline and silent for over seven days", () => {
    expect(isInactiveAgent(agent("a", { lifecycle: "archived" }), NOW)).toBe(
      true,
    );
    expect(isInactiveAgent(agent("a", { lifecycle: "revoked" }), NOW)).toBe(
      true,
    );
    expect(
      isInactiveAgent(
        agent("a", {
          wake_state: "offline",
          last_signal_at: ago(SILENT_AFTER_MS + 1),
        }),
        NOW,
      ),
    ).toBe(true);
    expect(isInactiveAgent(agent("a", { wake_state: "offline" }), NOW)).toBe(
      true,
    );
  });

  it("keeps a recently seen offline agent and answer-only agents", () => {
    expect(
      isInactiveAgent(
        agent("a", { wake_state: "offline", last_signal_at: ago(DAY) }),
        NOW,
      ),
    ).toBe(false);
    expect(
      isInactiveAgent(agent("a", { wake_state: "answer_only" }), NOW),
    ).toBe(false);
    expect(isActiveAgent(agent("a"), NOW)).toBe(true);
    expect(isActiveAgent(SYSTEM, NOW)).toBe(false);
    expect(isActiveAgent({ id: "actor:david", kind: "human" }, NOW)).toBe(
      false,
    );
  });
});

describe("resolveRecipient", () => {
  const claude = agent("claude", { host: "dev-box" });
  const codex = agent("codex", { host: "build-01" });
  const grok = agent("grok", { host: "build-01", wake_state: "answer_only" });

  it("keeps an active owner with no notice", () => {
    const plan = resolveRecipient({
      owner: claude,
      agents: [claude, codex],
      now: NOW,
    });
    expect(plan).toMatchObject({ reason: "", notice: "", none: false });
    expect(plan.recipient.id).toBe(claude.id);
  });

  it("keeps a human owner", () => {
    const human = { id: "actor:david", display: "David", actor_kind: "human" };
    expect(
      resolveRecipient({ owner: human, agents: [claude], now: NOW }).recipient,
    ).toBe(human);
  });

  it("honours the composer override over everything", () => {
    const plan = resolveRecipient({
      owner: SYSTEM,
      override: codex.id,
      agents: [claude, codex],
      hints: { cardActors: ["claude"] },
      now: NOW,
    });
    expect(plan.recipient.id).toBe(codex.id);
    expect(plan.notice).toBe("");
  });

  it("1. prefers the active assignee or last runner on the subject card", () => {
    const plan = resolveRecipient({
      owner: SYSTEM,
      agents: [claude, codex],
      defaultRecipientId: claude.id,
      hints: { cardActors: ["codex"], hosts: [] },
      now: NOW,
    });
    expect(plan.recipient.id).toBe(codex.id);
    expect(plan.reason).toBe("system");
    expect(plan.notice).toBe("System doesn’t take replies · sending to codex");
  });

  it("skips an inactive card actor", () => {
    const gone = agent("old", { lifecycle: "archived" });
    const plan = resolveRecipient({
      owner: SYSTEM,
      agents: [gone, claude],
      hints: { cardActors: ["old"] },
      now: NOW,
    });
    expect(plan.recipient.id).toBe(claude.id);
  });

  it("2. then an online agent on the owner's host", () => {
    const owner = agent("retired", {
      host: "build-01",
      lifecycle: "revoked",
    });
    const plan = resolveRecipient({
      owner,
      agents: [claude, grok, codex],
      defaultRecipientId: claude.id,
      now: NOW,
    });
    // grok is on build-01 but only answers on check-in; codex is online.
    expect(plan.recipient.id).toBe(codex.id);
    expect(plan.reason).toBe("inactive");
    expect(plan.notice).toBe("retired is inactive · sending to codex");
  });

  it("matches the loop's host hint by host display", () => {
    const remote = agent("remote", { host: "h-9", host_display: "Studio" });
    const plan = resolveRecipient({
      owner: SYSTEM,
      agents: [claude, remote],
      hints: { hosts: ["studio"] },
      now: NOW,
    });
    expect(plan.recipient.id).toBe(remote.id);
  });

  it("3. then the workspace default recipient", () => {
    const plan = resolveRecipient({
      owner: SYSTEM,
      agents: [claude, codex],
      defaultRecipientId: "codex",
      now: NOW,
    });
    expect(plan.recipient.id).toBe(codex.id);
  });

  it("4. then the first online agent, else the first active one", () => {
    expect(
      resolveRecipient({
        owner: SYSTEM,
        agents: [grok, codex],
        now: NOW,
      }).recipient.id,
    ).toBe(codex.id);
    expect(
      resolveRecipient({ owner: SYSTEM, agents: [grok], now: NOW }).recipient
        .id,
    ).toBe(grok.id);
  });

  it("has no recipient (and says so) with zero active agents", () => {
    const plan = resolveRecipient({
      owner: SYSTEM,
      agents: [SYSTEM, agent("old", { lifecycle: "revoked" })],
      now: NOW,
    });
    expect(plan).toMatchObject({
      recipient: null,
      none: true,
      notice: "No active agents available to receive replies",
    });
  });

  it("silently picks a fallback for a thread with no owner", () => {
    const plan = resolveRecipient({
      owner: null,
      agents: [claude],
      now: NOW,
    });
    expect(plan.recipient.id).toBe(claude.id);
    expect(plan.notice).toBe("");
  });

  it("is deterministic for the same input", () => {
    const input = {
      owner: SYSTEM,
      agents: [grok, codex, claude],
      now: NOW,
    };
    expect(resolveRecipient(input).recipient.id).toBe(
      resolveRecipient(input).recipient.id,
    );
  });
});

describe("fallbackHints", () => {
  it("reads loop assignees, last runners and hosts, newest proposal first", () => {
    const entries = [
      {
        kind: "proposal",
        loop_facts: [
          { assignee: { actor_id: "old", host_display: "old-host" } },
        ],
      },
      { kind: "message" },
      {
        kind: "proposal",
        loop_facts: [
          {
            assignee: { actor_id: "actor:claude", host_display: "Dev Box" },
            last_runner: { actor_id: "codex", host_display: "" },
          },
        ],
      },
    ];
    expect(fallbackHints(entries, { owner: "actor:grok" })).toEqual({
      cardActors: ["claude", "codex", "old", "grok"],
      hosts: ["dev box", "old-host"],
    });
    expect(fallbackHints(undefined, null)).toEqual({
      cardActors: [],
      hosts: [],
    });
  });
});
