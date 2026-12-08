// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it } from "vitest";
import AskLintChip from "../../src/lib/components/decide/AskLintChip.svelte";
import { normalizeLint } from "../../src/lib/askLint.js";

const lint = normalizeLint({
  policy_version: 3,
  mode: "warn",
  findings: [
    { code: "missing_by", severity: "error", level: "warn", message: "x" },
    {
      code: "possible_duplicate",
      severity: "error",
      level: "enforce",
      message: "x",
      waived: true,
      fix: { refs: ["event:ask-1", "event:ask-1"] },
    },
    { code: "recently_skipped", severity: "warn", level: "warn", message: "x" },
  ],
});
const text = (el) => el.textContent.replace(/\s+/g, " ").trim();
const href = (path) => `/o/acme/w/main${path}`;

afterEach(cleanup);

describe("AskLintChip", () => {
  it("is quiet until opened, then reads the findings in plain words", async () => {
    const { container } = render(AskLintChip, {
      lint,
      whyDifferent: "The earlier ask covered staging.",
      href,
      id: "inbox:ask-1",
    });
    const toggle = container.querySelector("[data-ask-lint-toggle]");
    expect(text(toggle)).toBe("2 policy warnings ›");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(container.querySelector("[data-ask-lint-panel]")).toBeNull();
    await fireEvent.click(toggle);
    const panel = container.querySelector("[data-ask-lint-panel]");
    expect(toggle.getAttribute("aria-controls")).toBe(panel.id);
    expect(
      [...panel.querySelectorAll("[data-ask-lint-finding]")].map(text),
    ).toEqual([
      "No deadline was given.",
      "Looks like another open ask from the same filer. · filer explained The similar ask",
    ]);
    expect(panel.querySelectorAll("[data-ask-lint-finding] a")).toHaveLength(1);
    expect(panel.querySelector("a").getAttribute("href")).toBe(
      "/o/acme/w/main/r/event%3Aask-1",
    );
    expect(text(panel.querySelector("[data-ask-why-different]"))).toBe(
      "Filer says what changed: The earlier ask covered staging.",
    );
    expect(text(panel.querySelector("[data-ask-lint-skipped]"))).toBe(
      "You recently skipped a similar ask.",
    );
    expect(panel.textContent).not.toMatch(/_/);
  });

  it("renders a static chip on a list row and nothing without findings", () => {
    const { container } = render(AskLintChip, { lint, compact: true });
    expect(container.querySelector("button")).toBeNull();
    expect(text(container)).toBe("2 policy warnings");
    cleanup();
    const empty = render(AskLintChip, { lint: null });
    expect(empty.container.textContent.trim()).toBe("");
  });
});
