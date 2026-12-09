// @vitest-environment jsdom
/**
 * I1 and I7. Watch renders from the one shared `brief.v1` fixture
 * (`contracts/fixtures/brief/brief.v1.json`, the same fixture the
 * `anx orient --json` golden reads). A brief schema change regenerates the
 * golden in one run: `pnpm -C web-ui exec vitest run tests/unit/briefGoldens.test.js -u`.
 */
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { readable } from "svelte/store";

vi.mock("$app/stores", () => ({
  page: readable({
    url: new URL("http://localhost/o/acme/w/main/watch"),
    params: { organization: "acme", workspace: "main" },
  }),
}));

import InitiativeRollupList from "../../src/lib/components/watch/InitiativeRollupList.svelte";
import { watchRows } from "../../src/lib/watchList.js";
import { BRIEF_COMPUTED_FIELDS, normalizeBrief } from "../../src/lib/brief.js";
import { lintComputed } from "./briefLint.js";
import fixture from "../../../contracts/fixtures/brief/brief.v1.json";

const brief = normalizeBrief(fixture);
const NOW = Date.parse("2026-10-15T09:00:00Z");
const watchProps = {
  rows: watchRows(brief.initiatives, Date.parse("2026-10-15T09:00:00Z")),
  now: NOW,
  hrefFor: (ref) => `/i/${ref}`,
  decideHref: (row) => `/inbox?initiative=${row.ref}`,
  fyi: brief.fyi,
};

/** Visible text, one line per block-ish element, whitespace collapsed. */
function textOf(root) {
  return [
    ...root.querySelectorAll(
      "[data-decision-ref], [data-collection-row], h2, h3, button[aria-expanded]",
    ),
  ]
    .filter(
      (el) =>
        !el.closest("[data-decision-ref], [data-collection-row]") ||
        el.matches("[data-decision-ref], [data-collection-row]"),
    )
    .map((el) => el.textContent.replace(/\s+/g, " ").trim())
    .join("\n");
}

afterEach(cleanup);

describe("brief.v1 fixture renders Watch (I7)", () => {
  it("carries default promises and principal-owned digest fields in the shared contract", () => {
    expect(BRIEF_COMPUTED_FIELDS.has("daily_digest")).toBe(true);
    for (const field of ["ref", "title", "reason"]) {
      expect(BRIEF_COMPUTED_FIELDS.has(`daily_digest.${field}`)).toBe(true);
    }
    expect(fixture.daily_digest.map((row) => row.reason)).toEqual([
      "default_promise_lapsed",
      "awaiting_owner",
    ]);
    expect(brief.dailyDigest).toEqual(fixture.daily_digest);
    expect(normalizeBrief({}).dailyDigest).toEqual([]);
    const raw = fixture.initiatives.find(
      (row) => row.ref === "card:observability",
    );
    const normalized = brief.initiatives.find((row) => row.ref === raw.ref);
    expect(raw.promise.source).toBe("default");
    expect(normalized.promise).toMatchObject({
      source: "default",
      at: raw.promise.at,
    });
  });

  it("Watch golden", async () => {
    const { container } = render(InitiativeRollupList, watchProps);
    await expect(textOf(container) + "\n").toMatchFileSnapshot(
      "goldens/watch.brief.v1.txt",
    );
  });
});

describe("computed-source lint (I1)", () => {
  it("the Watch list", () => {
    const { container } = render(InitiativeRollupList, watchProps);
    expect(lintComputed(container)).toEqual([]);
  });

  it("flags unattributed computed text", () => {
    const root = document.createElement("div");
    root.innerHTML =
      '<p>9d past</p><span data-source="computed:health">x</span>';
    expect(lintComputed(root)).toHaveLength(2);
  });
});
