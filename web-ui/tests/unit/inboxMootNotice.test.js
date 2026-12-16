import { describe, expect, it } from "vitest";
import { mootNotice } from "../../src/lib/inboxMoot.js";
import { rowCue } from "../../src/lib/inboxThreadModel.js";

describe("possibly_moot in the Inbox", () => {
  const flagged = {
    has_open_proposal: true,
    possibly_moot: {
      flagged: true,
      code: "subject_decided",
      reason: "a decision by ada was recorded on this card after the ask",
      note_ref: "event:note-1",
      decided_by: "ada",
      decided_at: "2026-12-07T14:00:00Z",
    },
  };

  it("reads the reason and the deciding note", () => {
    expect(mootNotice(flagged)).toEqual({
      code: "subject_decided",
      reason: "a decision by ada was recorded on this card after the ask",
      ref: "event:note-1",
      label: "the deciding note",
      by: "ada",
      at: "2026-12-07T14:00:00Z",
    });
  });

  it("links a ruling when a ruling overtook the ask", () => {
    const notice = mootNotice({
      possibly_moot: {
        flagged: true,
        code: "linked_ruling",
        ruling_ref: "ruling:R-1",
      },
    });
    expect(notice.ref).toBe("ruling:R-1");
    expect(notice.label).toBe("the ruling");
  });

  it("is absent unless flagged", () => {
    expect(mootNotice({ possibly_moot: { flagged: false } })).toBeNull();
    expect(mootNotice({})).toBeNull();
    expect(mootNotice(null)).toBeNull();
  });

  it("badges the row ahead of the plain decision cue", () => {
    expect(rowCue(flagged)).toEqual({ text: "possibly moot", tone: "warn" });
    expect(rowCue({ has_open_proposal: true }).text).toBe("needs a decision");
  });
});
