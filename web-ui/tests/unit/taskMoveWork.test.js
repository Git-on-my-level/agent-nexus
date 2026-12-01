import { expect, it, vi } from "vitest";
vi.mock("../../src/lib/mutationOutbox.js", () => ({
  enqueueLocalMutation: vi.fn(),
}));
import { taskMoveDraft, taskMoveRequest } from "../../src/lib/taskMoveWork.js";
const work = {
  ref: "card:one",
  board_ref: "board:one",
  version: 7,
  phase: "review",
  source: { authority: "nexus" },
};
it("freezes original bases, end anchor and completion evidence", () => {
  const options = {
    boardToken: "original",
    beforeCardId: "",
    resolutionRefs: ["artifact:proof"],
  };
  const draft = taskMoveDraft(work, "done", options);
  options.resolutionRefs.push("artifact:new");
  work.version = 8;
  expect(taskMoveRequest(draft, "human", "replay").request.body).toEqual({
    actor_id: "human",
    request_key: "replay",
    column_key: "done",
    if_board_updated_at: "original",
    if_version: 7,
    before_card_id: "",
    resolution: "done",
    resolution_refs: ["artifact:proof"],
  });
  work.version = 7;
});
it("posts an owner mention and evidence on the source initiative", () => {
  const draft = taskMoveDraft(
    { ...work, thread_id: "discussion", source: { authority: "github" } },
    "done",
    { resolutionRefs: ["event:proof"], ownerHandle: "worker.host" },
  );
  const sent = taskMoveRequest(draft, "original-human", "receipt");
  expect(sent.operation).toBe("events.create");
  expect(sent.request).toMatchObject({
    request_key: "receipt",
    event: {
      type: "message_posted",
      actor_id: "original-human",
      refs: ["thread:discussion", "card:one", "event:proof"],
      payload: { text: expect.stringMatching(/^@worker.host /) },
    },
  });
});
it("fails closed without task and board bases or completion evidence", () => {
  expect(() =>
    taskMoveRequest(taskMoveDraft(work, "review"), "human", "key"),
  ).toThrow(/initiative changed/);
  expect(() =>
    taskMoveRequest(
      taskMoveDraft({ ...work, version: undefined }, "review", {
        boardToken: "stamp",
      }),
      "human",
      "key",
    ),
  ).toThrow(/initiative changed/);
  expect(() =>
    taskMoveRequest(
      taskMoveDraft(work, "done", { boardToken: "stamp" }),
      "human",
      "key",
    ),
  ).toThrow(/evidence/);
});
