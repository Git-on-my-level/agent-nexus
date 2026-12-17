import { describe, expect, it } from "vitest";
import { followThroughNotice } from "../../src/lib/inboxFollowThrough.js";

const proposal = { id: "ev_1", kind: "proposal", title: "Merge the fix?" };
const agent = (wake_state, extra = {}) => ({
  id: "actor:builder",
  actor_kind: "agent",
  display: "builder on m5",
  host: "m5",
  wake_state,
  ...extra,
});

describe("followThroughNotice", () => {
  it("warns before the click when the owner is offline", () => {
    const notice = followThroughNotice(proposal, agent("offline"));
    expect(notice).toMatchObject({ state: "offline", tone: "warn" });
    expect(notice.text).toBe(
      "No live agent connected — answering records your decision only; no automated follow-through will run.",
    );
  });

  it("says an answer-only owner reads it on the next check-in", () => {
    const notice = followThroughNotice(proposal, agent("answer_only"));
    expect(notice).toMatchObject({ state: "answer_only", tone: "" });
    expect(notice.text).toContain("builder reads it on its next check-in");
    expect(notice.text).toContain("nothing runs automatically");
  });

  it("stays quiet for a live bridge or webhook, a Core action or no owner", () => {
    expect(followThroughNotice(proposal, agent("online"))).toBeNull();
    expect(
      followThroughNotice(
        proposal,
        agent("online", { wake_transport: "webhook" }),
      ),
    ).toBeNull();
    expect(
      followThroughNotice(
        { ...proposal, execution_mode: "core_action" },
        agent("offline"),
      ),
    ).toBeNull();
    expect(followThroughNotice(proposal, null)).toBeNull();
    expect(followThroughNotice(null, agent("offline"))).toBeNull();
  });
});
