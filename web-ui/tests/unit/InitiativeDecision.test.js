// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, expect, it } from "vitest";

import InitiativeDecision from "../../src/lib/components/initiative/InitiativeDecision.svelte";

const href = (path) => `/o/acme/w/main${path}`;
const NOW = Date.parse("2026-10-15T09:00:00Z");

afterEach(cleanup);

it("links an open decision to its Inbox thread and previews the recommendation", () => {
  const { container, getByRole } = render(InitiativeDecision, {
    now: NOW,
    workspaceHref: href,
    decision: {
      ref: "ask:91",
      kind: "ask",
      inboxItemId: "thread-91",
      title: "Merge battery-v2 calibration?",
      recommendation: { action: "Merge it", why: "The curve is signed off." },
      proposals: ["Merge it", "Hold for another run"],
      alternatives: [{ action: "Recalibrate", consequence: "Another week" }],
      decideBy: "2026-10-16T00:00:00Z",
    },
  });
  const link = getByRole("link", { name: /Merge battery-v2 calibration/ });
  expect(link.getAttribute("href")).toBe("/o/acme/w/main/inbox/thread-91");
  expect(container.textContent).toContain("Merge it");
  expect(container.textContent).toContain("2 other options");
  expect(
    container.querySelector("[data-decision-ref]").dataset.decisionRef,
  ).toBe("ask:91");
  expect(container.querySelector("[data-source]").dataset.source).toBe(
    "computed:decisions.decide_by",
  );
});

it("sends a host enrollment to Access", () => {
  const { getByRole } = render(InitiativeDecision, {
    workspaceHref: href,
    decision: {
      ref: "ask:host",
      kind: "host",
      title: "Enroll a host",
      inboxItemId: "thread-host",
    },
  });
  expect(
    getByRole("link", { name: /Enroll a host/ }).getAttribute("href"),
  ).toBe("/o/acme/w/main/access");
  expect(getByRole("link").textContent).toContain("Review in Access");
});
