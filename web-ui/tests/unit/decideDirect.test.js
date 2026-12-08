import { describe, expect, it } from "vitest";

import {
  askCount,
  directDecisionResult,
  fetchMoreDecisions,
  mergeDecisions,
} from "../../src/lib/decideDirect.js";

const ask = (id, extra = {}) => ({
  ref: `inbox:${id}`,
  inboxItemId: id,
  title: id,
  ...extra,
});

describe("decideDirect", () => {
  it("counts a batch by its members and skips asks already on screen", () => {
    const batch = ask("batch", {
      batch: {
        count: 2,
        members: [ask("a"), ask("b")],
      },
    });
    expect(askCount([ask("solo"), batch])).toBe(3);
    expect(
      mergeDecisions([batch], [ask("b"), ask("c")]).map((row) => row.ref),
    ).toEqual(["inbox:batch", "inbox:c"]);
  });

  it("treats a missing or closed ask as gone and any other failure as an error", () => {
    expect(directDecisionResult(null, { status: 404 }).status).toBe("gone");
    expect(directDecisionResult(null, { status: 409 }).status).toBe("gone");
    expect(
      directDecisionResult(null, { body: { error: { code: "not_open" } } })
        .status,
    ).toBe("gone");
    expect(directDecisionResult(null, { status: 500 }).status).toBe("error");
    expect(directDecisionResult({}, null).status).toBe("error");
    const open = directDecisionResult(
      { decision: { ref: "inbox:open", inbox_item_id: "open", title: "Open" } },
      null,
    );
    expect(open.status).toBe("open");
    expect(open.decision.title).toBe("Open");
  });

  it("walks past a page that only repeats asks already shown", async () => {
    const calls = [];
    const client = {
      async listBriefDecisions(filters) {
        calls.push(filters);
        if (calls.length === 1) {
          return {
            decisions: [{ ref: "inbox:a", inbox_item_id: "a", title: "A" }],
            next_cursor: "next",
            total: 3,
          };
        }
        return {
          decisions: [{ ref: "inbox:b", inbox_item_id: "b", title: "B" }],
          next_cursor: "",
          total: 3,
        };
      },
    };
    const page = await fetchMoreDecisions(client, { shown: [ask("a")] });
    expect(calls.map((call) => call.cursor)).toEqual([undefined, "next"]);
    expect(page.decisions.map((row) => row.ref)).toEqual(["inbox:b"]);
    expect(page.done).toBe(true);
    expect(page.total).toBe(3);
  });
});
