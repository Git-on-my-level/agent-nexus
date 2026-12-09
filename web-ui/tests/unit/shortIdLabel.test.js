import { describe, expect, it } from "vitest";

import { shortIdLabel } from "../../src/lib/shortIdLabel.js";

describe("shortIdLabel", () => {
  it("shortens identifiers and leaves a readable handle alone", () => {
    expect(shortIdLabel("actor:actor-gds-qa")).toBe("actor-gds-qa");
    expect(shortIdLabel("agent_6400c2d2-1111-2222-3333-444455556666")).toBe(
      "agent 6400c2d2",
    );
    expect(shortIdLabel("6400c2d2-1111-2222-3333-444455556666")).toBe(
      "id 6400c2d2",
    );
    expect(shortIdLabel("")).toBe("");
  });
});
