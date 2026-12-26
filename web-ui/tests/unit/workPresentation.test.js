import { describe, expect, it } from "vitest";
import {
  freshness,
  safeSourceHref,
  phaseGroups,
  cardIdFromWork,
  sortWorkBoardItems,
} from "../../src/lib/work/presentation.js";

describe("work evidence presentation", () => {
  const now = Date.parse("2026-09-01T12:00:00Z");
  it("does not call a recent check progress or invent freshness without a policy", () => {
    expect(freshness({ observedAt: "2026-09-01T11:59:00Z" }, now).key).toBe(
      "unknown",
    );
    expect(freshness({ staleAfter: "2026-09-01T13:00:00Z" }, now).key).toBe(
      "unknown",
    );
    expect(
      freshness(
        {
          observedAt: "2026-09-01T11:59:00Z",
          staleAfter: "2026-09-01T13:00:00Z",
        },
        now,
      ).key,
    ).toBe("fresh");
  });
  it("keeps failure and stale last-good evidence visible", () => {
    expect(
      freshness(
        {
          observedAt: "2026-09-01T10:00:00Z",
          staleAfter: "2026-09-01T11:00:00Z",
        },
        now,
      ).key,
    ).toBe("stale");
    expect(
      freshness(
        {
          observedAt: "2026-09-01T10:00:00Z",
          staleAfter: "2026-09-01T13:00:00Z",
          error: "Access denied",
        },
        now,
      ),
    ).toMatchObject({
      key: "error",
      label: "Can't reach source · last good read kept",
    });
    // The label names the source when we know which one we could not reach.
    expect(
      freshness(
        {
          observedAt: "2026-09-01T10:00:00Z",
          staleAfter: "2026-09-01T13:00:00Z",
          error: "Access denied",
          sourceName: "GitHub",
        },
        now,
      ),
    ).toMatchObject({
      key: "error",
      label: "Can't reach GitHub · last good read kept",
      kept: true,
    });
    // Once the window has passed the failure is the reader's problem.
    expect(
      freshness(
        {
          observedAt: "2026-09-01T10:00:00Z",
          staleAfter: "2026-09-01T11:00:00Z",
          error: "Access denied",
        },
        now,
      ),
    ).toMatchObject({ key: "error", kept: false });
  });
  it("shows malformed dates and future-clock observations as unknown", () => {
    expect(
      freshness({ observedAt: "invalid", staleAfter: "invalid" }, now).key,
    ).toBe("unknown");
    expect(
      freshness(
        {
          observedAt: "2026-09-01T13:00:00Z",
          staleAfter: "2026-09-01T14:00:00Z",
        },
        now,
      ).key,
    ).toBe("unknown");
  });
  it("only offers absolute http(s) source links", () => {
    for (const value of [
      "javascript:alert(1)",
      "data:text/html,test",
      "/work",
      "file:///tmp/a",
      "https://user:secret@example.test/",
    ])
      expect(safeSourceHref(value)).toBe("");
    expect(safeSourceHref("https://example.test/issues/1")).toBe(
      "https://example.test/issues/1",
    );
  });
  it("board and table retain the same records and unfamiliar phases", () => {
    const records = [
      { id: "a", phase: "active", title: "One" },
      { id: "b", phase: "vendor_pause", title: "Two" },
      { id: "c", title: "Three" },
    ];
    expect(
      phaseGroups(records)
        .flatMap((group) => group.items)
        .map((item) => item.id)
        .sort(),
    ).toEqual(["a", "b", "c"]);
    expect(
      phaseGroups(records).some((group) => group.key === "vendor_pause"),
    ).toBe(true);
  });
  it("identifies work by public ref, not storage id", () => {
    expect(
      cardIdFromWork({ id: "uuid-1", ref: "card:release", handle: "release" }),
    ).toBe("card:release");
    expect(cardIdFromWork({ handle: "release" })).toBe("release");
    expect(cardIdFromWork({ id: "uuid-1" })).toBe("");
  });
  it("sorts board columns by board then rank", () => {
    expect(
      sortWorkBoardItems([
        { ref: "card:b", board_ref: "board:z", rank: "1" },
        { ref: "card:a", board_ref: "board:a", rank: "2" },
        { ref: "card:c", board_ref: "board:a", rank: "1" },
      ]).map((item) => item.ref),
    ).toEqual(["card:c", "card:a", "card:b"]);
  });
});

describe("instants in core's messages read as times, not ISO strings", () => {
  it("replaces RFC 3339 instants and leaves other text alone", async () => {
    const { humanizeInstants } = await import("$lib/work/presentation.js");
    const soon = new Date(Date.now() + 4.5 * 60_000).toISOString();
    expect(humanizeInstants(`rate limited; next attempt at ${soon}`)).toBe(
      "rate limited; next attempt in 4 min",
    );
    const ago = new Date(Date.now() - 3.5 * 60_000).toISOString();
    expect(humanizeInstants(`last read ${ago}`)).toBe("last read 3 min ago");
    expect(humanizeInstants("no dates here")).toBe("no dates here");
    expect(humanizeInstants(undefined)).toBe("");
  });
});

describe("read errors are explained in the reader's words", () => {
  it("maps known codes to a sentence and falls back to the message", async () => {
    const { readErrorExplanation } = await import("$lib/work/presentation.js");
    expect(
      readErrorExplanation({
        code: "policy_denied",
        message: "Generated reader has no active version",
      }),
    ).toMatch(/no approved version yet/);
    expect(readErrorExplanation({ code: "weird_code" })).toBe("weird code");
    expect(
      readErrorExplanation({ code: "other", message: "GitHub said 502" }),
    ).toBe("GitHub said 502");
    expect(readErrorExplanation("")).toBe("");
  });
});

describe("freshness names the cause of a failed read", () => {
  it("blames the reader, not the source, for local causes", async () => {
    const { freshness } = await import("$lib/work/presentation.js");
    expect(
      freshness({ error: { code: "policy_denied" }, sourceName: "GitHub" }),
    ).toMatchObject({ key: "error", label: "Reader not ready" });
    expect(
      freshness({ error: { code: "rate_limited" }, sourceName: "GitHub" }),
    ).toMatchObject({ key: "error", label: "Rate limited" });
    expect(
      freshness({ error: { code: "unavailable" }, sourceName: "GitHub" }),
    ).toMatchObject({ key: "error", label: "Can't reach GitHub" });
  });
});

describe("task table noise pass", () => {
  it("orders by attention and keeps the incoming order within a phase", async () => {
    const { sortWorkByAttention } = await import("$lib/work/presentation.js");
    const rows = [
      { ref: "card:done", phase: "done" },
      { ref: "card:backlog", phase: "backlog" },
      { ref: "card:progress-a", phase: "in_progress" },
      { ref: "card:odd", phase: "vendor_waiting" },
      { ref: "card:blocked", phase: "blocked" },
      { ref: "card:cancelled", phase: "cancelled" },
      { ref: "card:progress-b", phase: "in_progress" },
      { ref: "card:review", phase: "review" },
      { ref: "card:ready", phase: "ready" },
    ];
    expect(sortWorkByAttention(rows).map((row) => row.ref)).toEqual([
      "card:blocked",
      "card:progress-a",
      "card:progress-b",
      "card:review",
      "card:ready",
      "card:backlog",
      "card:odd",
      "card:done",
      "card:cancelled",
    ]);
  });

  it("folds tasks that mirror one source item into the one whose reader works", async () => {
    const { dedupeWorkBySource } = await import("$lib/work/presentation.js");
    const failing = {
      ref: "card:208-jit",
      source: {
        authority: "github",
        connection_id: "github-jit",
        native_id: "org/repo#208",
      },
      freshness: { last_observed_at: "2026-09-01T12:00:00Z" },
      refresh: { last_error: { code: "policy_denied" } },
    };
    const working = {
      ref: "card:208",
      source: {
        authority: "github",
        connection_id: "github-main",
        native_id: "org/repo#208",
      },
      freshness: { last_observed_at: "2026-09-01T11:00:00Z" },
    };
    const native = { ref: "card:native", source: { authority: "nexus" } };
    const other = {
      ref: "card:209",
      source: { authority: "github", native_id: "org/repo#209" },
    };
    const { records, folded } = dedupeWorkBySource([
      failing,
      native,
      working,
      other,
    ]);
    expect(records.map((row) => row.ref)).toEqual([
      "card:native",
      "card:208",
      "card:209",
    ]);
    expect(folded["card:208"].map((row) => row.ref)).toEqual(["card:208-jit"]);
  });

  it("names a connection for a person and keeps the id out of the label", async () => {
    const { connectionName } = await import("$lib/work/presentation.js");
    expect(
      connectionName({ authority: "github", connection_id: "github-main" }),
    ).toBe("GitHub · main");
    expect(
      connectionName({ authority: "multica", connection_id: "studio_team" }),
    ).toBe("Multica · studio team");
    expect(connectionName({ authority: "github" })).toBe("GitHub");
  });
});
