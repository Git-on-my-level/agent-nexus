import { describe, expect, it } from "vitest";

import {
  answeredAskId,
  draftFromEvent,
  draftFromTimeline,
  draftProblem,
  promoteErrorCopy,
  promotedCopy,
  rulingRequest,
} from "../../src/lib/promoteRuling.js";

describe("promote drafts", () => {
  it("builds a draft from the Inbox timeline", () => {
    expect(
      draftFromTimeline(
        { id: "resp-1", proposal_event_id: "ask-1", chosen_text: "Merge" },
        { id: "ask-1", title: "Merge the calibration?" },
      ),
    ).toEqual({
      askRef: "event:ask-1",
      question: "Merge the calibration?",
      answer: "Merge",
      kind: "answer",
    });
    expect(draftFromTimeline({})).toBeNull();
  });

  it("builds a draft from a response event and its ask", () => {
    const response = {
      id: "resp-1",
      type: "human_attention_responded",
      payload: { request_event_ref: "event:ask-1", response_text: "Merge" },
    };
    expect(answeredAskId(response)).toBe("ask-1");
    expect(
      draftFromEvent(response, {
        ask: { id: "ask-1", payload: { title: "Merge the calibration?" } },
      }),
    ).toEqual({
      askRef: "event:ask-1",
      question: "Merge the calibration?",
      answer: "Merge",
      kind: "answer",
    });
  });

  it("builds a draft from the ask itself, with the answer from the URL", () => {
    const ask = { id: "ask-1", payload: { title: "Rotate keys?" } };
    expect(answeredAskId(ask)).toBe("");
    expect(draftFromEvent(ask, { answer: "Yes" })).toEqual({
      askRef: "event:ask-1",
      question: "Rotate keys?",
      answer: "Yes",
      kind: "answer",
    });
    expect(draftFromEvent(null)).toBeNull();
  });
});

describe("the request", () => {
  const draft = {
    askRef: "event:ask-1",
    question: "Q",
    answer: " Merge ",
    kind: "answer",
  };

  it("validates before sending", () => {
    expect(draftProblem(draft)).toBe("");
    expect(draftProblem({ ...draft, answer: " " })).toMatch(/Write the answer/);
    expect(draftProblem({ ...draft, kind: "not_a_decision", answer: "" })).toBe(
      "",
    );
    expect(draftProblem({ ...draft, answer: "x".repeat(2001) })).toMatch(
      /2000/,
    );
    expect(draftProblem({ ...draft, askRef: "" })).toMatch(/can’t be found/);
  });

  it("posts ask_ref, kind and answer", () => {
    expect(rulingRequest(draft)).toEqual({
      ask_ref: "event:ask-1",
      kind: "answer",
      answer: "Merge",
    });
    expect(rulingRequest({ ...draft, kind: "not_a_decision" })).toEqual({
      ask_ref: "event:ask-1",
      kind: "not_a_decision",
      answer: "",
    });
  });

  it("explains failures plainly", () => {
    expect(promoteErrorCopy({ status: 409, code: "ask_open" })).toMatch(
      /still open/,
    );
    expect(promoteErrorCopy({ status: 404 })).toMatch(/no longer visible/);
    expect(promoteErrorCopy({ status: 403 })).toMatch(/Only a person/);
    expect(promoteErrorCopy({ status: 500, message: "" })).toMatch(
      /couldn’t be saved/,
    );
  });

  it("confirms what the ruling does", () => {
    expect(promotedCopy({ question: "Merge?", kind: "answer" })).toBe(
      "Standing ruling saved: “Merge?” is answered the same way from now on.",
    );
    expect(
      promotedCopy(null, { question: "", kind: "not_a_decision" }),
    ).toMatch(/filed as an FYI/);
  });
});
