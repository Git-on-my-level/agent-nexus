// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import { tick } from "svelte";

const stores = await vi.hoisted(async () => {
  const { writable } = await import("svelte/store");
  const scope = JSON.stringify(["org", "workspace", "principal"]);
  return {
    readerScope: writable(scope),
    mutationOutbox: writable([]),
    mutationConfirmations: writable({}),
    enqueueLocalMutation: vi.fn(async (entry) => entry),
    askPolicy: writable({
      scope,
      data: {
        active: { rules: {} },
        proposed: [
          {
            version: 1,
            status: "proposed",
            rules: {},
            evidence: ["event:same", "event:same", "event:other"],
          },
        ],
      },
    }),
  };
});

vi.mock("$lib/readerScope.js", async (original) => ({
  ...(await original()),
  readerScope: stores.readerScope,
}));
vi.mock("$lib/mutationOutbox.js", () => ({
  mutationOutbox: stores.mutationOutbox,
  mutationConfirmations: stores.mutationConfirmations,
  enqueueLocalMutation: stores.enqueueLocalMutation,
  discardMutation: vi.fn(),
  editMutation: vi.fn(),
  retryMutation: vi.fn(),
}));
vi.mock("$lib/askPolicyWork.js", () => ({
  askPolicy: stores.askPolicy,
  loadAskPolicy: vi.fn(),
  watchAskPolicyConfirmations: vi.fn(),
  enqueuePolicyDecision: vi.fn(),
  decisionTarget: (version) => `ask-policy:decision:${version}`,
}));

import { authenticatedAgent } from "$lib/authSession.js";
import PolicyProposals from "$lib/components/decide/PolicyProposals.svelte";
import DecisionRuling from "$lib/components/decide/DecisionRuling.svelte";
import { RULING_REVOKE } from "$lib/standingRulingSend.js";

afterEach(() => {
  cleanup();
  authenticatedAgent.set(null);
  stores.enqueueLocalMutation.mockClear();
});

it.each([
  ["Confirm", "live"],
  ["Confirm as shadow only", "shadow"],
])(
  "persists the matcher mode when the reader chooses %s",
  async (name, mode) => {
    authenticatedAgent.set({ principal_kind: "human" });
    const id = "R-20261201-01";
    const { getByRole } = render(DecisionRuling, {
      ruling: {
        ruling_id: id,
        question: "Ruling with a matcher",
        status: "proposed",
        matcher: {
          effect: "surface",
          predicates: [{ field: "topic", op: "eq", value: "rollout" }],
        },
      },
      href: "/decide",
    });
    await fireEvent.click(getByRole("button", { name, exact: true }));
    expect(stores.enqueueLocalMutation).toHaveBeenCalledTimes(1);
    expect(stores.enqueueLocalMutation).toHaveBeenCalledWith(
      expect.objectContaining({
        target: `ruling-confirm:${id}`,
        request: { id, body: { mode, idempotency_key: expect.any(String) } },
      }),
    );
  },
);

it("queues a revoke when the reader rejects a matcher proposal", async () => {
  authenticatedAgent.set({ principal_kind: "human" });
  const id = "R-20261201-01";
  const { getByRole } = render(DecisionRuling, {
    ruling: {
      ruling_id: id,
      question: "Ruling with a matcher",
      status: "proposed",
      matcher: {
        effect: "surface",
        predicates: [{ field: "topic", op: "eq", value: "rollout" }],
      },
    },
    href: "/decide",
  });
  await fireEvent.click(getByRole("button", { name: "Reject", exact: true }));
  expect(stores.enqueueLocalMutation).toHaveBeenCalledOnce();
  expect(stores.enqueueLocalMutation).toHaveBeenCalledWith(
    expect.objectContaining({
      target: `ruling-revoke:${id}`,
      operation: RULING_REVOKE,
      request: { id },
    }),
  );
});

it("renders each evidence link once and waits for a known human to offer a decision", async () => {
  const { container } = render(PolicyProposals, { href: (path) => path });
  const proposal = container.querySelector("[data-policy-proposal]");
  expect(proposal.querySelectorAll('a[href^="/r/"]')).toHaveLength(2);
  expect(proposal.querySelector("[data-policy-confirm]")).toBeNull();
  authenticatedAgent.set({ principal_kind: "agent" });
  await tick();
  expect(proposal.querySelector("[data-policy-reject]")).toBeNull();
  authenticatedAgent.set({ principal_kind: "human" });
  await tick();
  expect(proposal.querySelector("[data-policy-confirm]")).not.toBeNull();
  expect(proposal.querySelector("[data-policy-reject]")).not.toBeNull();
});

it("requires a human principal for ruling confirmation as well", async () => {
  const { queryByRole } = render(DecisionRuling, {
    ruling: { ruling_id: "R-20261201-01", title: "Ruling", status: "proposed" },
    href: (path) => path,
  });
  const confirm = () => queryByRole("button", { name: /^Confirm/ });
  expect(confirm()).toBeNull();
  authenticatedAgent.set({ principal_kind: "agent" });
  await tick();
  expect(confirm()).toBeNull();
  authenticatedAgent.set({ principal_kind: "human" });
  await tick();
  expect(confirm()).not.toBeNull();
});
