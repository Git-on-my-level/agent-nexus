import { describe, expect, it } from "vitest";

import {
  actorName,
  humanizeActorId,
  rulingSummary,
} from "../../src/lib/inboxContextModel.js";

describe("actorName", () => {
  const people = [
    {
      id: "actor:claude_on_dev",
      display: "claude on dev",
      kind: "agent",
      host: "dev",
    },
    { id: "david", display: "David Z", kind: "human" },
  ];

  it("resolves participants and roster agents by bare id", () => {
    expect(actorName("actor:claude_on_dev", { people })).toBe("claude");
    expect(actorName("actor:david", { people })).toBe("David Z");
  });

  it("uses the directory lookup next", () => {
    const lookup = (id) => (id === "actor:pm" ? "Priya" : "Unknown actor");
    expect(actorName("pm", { people, lookup })).toBe("Priya");
  });

  it("ignores a lookup that only echoes the id", () => {
    expect(actorName("actor:ghost", { lookup: (id) => id })).toBe("ghost");
  });

  it("reads an actor object's own display", () => {
    expect(actorName({ id: "actor:x", display: "codex on build" })).toBe(
      "codex",
    );
  });

  it("never shows a typed prefix", () => {
    expect(humanizeActorId("actor:claude_on_dev-box")).toBe(
      "claude on dev-box",
    );
    expect(humanizeActorId("actor:system")).toBe("System");
    expect(humanizeActorId("actor_ext_1234")).toBe("Workspace member");
    expect(actorName("", {})).toBe("");
  });
});

describe("rulingSummary", () => {
  it("reads a standing ruling as question and answer", () => {
    expect(
      rulingSummary({
        id: "R-20261201-01",
        ref: "ruling:R-20261201-01",
        question: "Merge the calibration?",
        answer: "Merge after the rerun",
      }),
    ).toEqual({
      ref: "ruling:R-20261201-01",
      question: "Merge the calibration?",
      answer: "Merge after the rerun",
    });
  });

  it("words a not-a-decision ruling", () => {
    expect(
      rulingSummary({ id: "R-1", kind: "not_a_decision", question: "Ping?" })
        .answer,
    ).toMatch(/FYI/);
  });

  it("builds the ref from an id and keeps a bare ref out of the text", () => {
    expect(rulingSummary({ id: "R-2", title: "T" }).ref).toBe("ruling:R-2");
    expect(rulingSummary("ruling:R-3")).toEqual({
      ref: "ruling:R-3",
      question: "",
      answer: "",
    });
  });
});
