import { describe, expect, it } from "vitest";

import {
  humanActorIdSet,
  isHumanNextActor,
} from "../../src/lib/humanActors.js";

const task = (fields) => ({ ref: "card:one", ...fields });

describe("human next actor", () => {
  const humans = humanActorIdSet(
    [{ id: "actor-jordan", tags: ["human"] }],
    [{ actor_id: "actor-pat", principal_kind: "human" }],
  );

  it("counts people and explicit human refs, not unknown ids", () => {
    expect(isHumanNextActor(task({ next_actor: "actor-jordan" }), humans)).toBe(
      true,
    );
    expect(
      isHumanNextActor(task({ next_actor: "actor:actor-pat" }), humans),
    ).toBe(true);
    expect(isHumanNextActor(task({ next_actor: "human:ada" }), humans)).toBe(
      true,
    );
    expect(isHumanNextActor(task({ next_actor: "actor-codex" }), humans)).toBe(
      false,
    );
    expect(isHumanNextActor(task({ next_actor: "" }), humans)).toBe(false);
    expect(isHumanNextActor(task({ next_actor: "actor-jordan" }), null)).toBe(
      false,
    );
  });
});
