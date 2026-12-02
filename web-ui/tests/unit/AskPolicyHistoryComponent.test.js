// @vitest-environment jsdom
import { cleanup, fireEvent, render, within } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";

const mock = await vi.hoisted(async () => {
  const { writable } = await import("svelte/store");
  return {
    readerScope: writable(JSON.stringify(["org", "workspace", "principal"])),
    mutationOutbox: writable([]),
    mutationConfirmations: writable({}),
    listAskPolicyVersions: vi.fn(),
    loadAskPolicy: vi.fn(),
    enqueuePolicyRestore: vi.fn(),
    discardMutation: vi.fn(),
  };
});

vi.mock("$lib/coreClient", () => ({
  coreClient: { listAskPolicyVersions: mock.listAskPolicyVersions },
}));
vi.mock("$lib/readerScope.js", async (original) => ({
  ...(await original()),
  readerScope: mock.readerScope,
}));
vi.mock("$lib/mutationOutbox.js", () => ({
  mutationOutbox: mock.mutationOutbox,
  mutationConfirmations: mock.mutationConfirmations,
  discardMutation: mock.discardMutation,
  editMutation: vi.fn(),
  retryMutation: vi.fn(),
}));
vi.mock("$lib/askPolicyWork.js", () => ({
  loadAskPolicy: mock.loadAskPolicy,
  enqueuePolicyRestore: mock.enqueuePolicyRestore,
  restoreTarget: (version) => `ask-policy:restore:${version}`,
}));

import AskPolicyHistory from "$lib/components/decide/AskPolicyHistory.svelte";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mock.mutationOutbox.set([]);
});

it("reviews even a restore outside the loaded history page and resends only the new base", async () => {
  const old = { rules: { lint: { mode: "warn" } }, notes_md: "Old notes" };
  const active = { version: 3, rules: { lint: { mode: "warn" } } };
  const latest = {
    version: 4,
    rules: { lint: { mode: "enforce" } },
    notes_md: "Current notes",
  };
  mock.listAskPolicyVersions.mockResolvedValue({ versions: [active] });
  mock.loadAskPolicy.mockResolvedValue({ active: latest });
  mock.mutationOutbox.set([
    {
      key: "old-restore",
      operation: "asks.policy.edit",
      target: "ask-policy:restore:2",
      state: "attention",
      failure: { status: 409 },
      request: { body: { ...old, base_version: 3 } },
    },
  ]);

  const { getByRole, queryByRole, getByText, findByRole } = render(
    AskPolicyHistory,
    { active, href: "/decide/preferences" },
  );
  expect(getByText("Loading versions…")).toBeTruthy();
  expect(queryByRole("button", { name: "Retry send" })).toBeNull();
  await fireEvent.click(getByRole("button", { name: "Review the latest" }));
  const review = within(
    await findByRole("group", { name: "Restore version 2" }),
  );
  expect(review.getByText("Restore version 2 over version 4?")).toBeTruthy();
  expect(
    review.getByText("This restore loosens your preferences."),
  ).toBeTruthy();
  expect(review.getByText(/Current notes/)).toBeTruthy();
  expect(review.getByText(/Old notes/)).toBeTruthy();
  expect(mock.enqueuePolicyRestore).not.toHaveBeenCalled();
  expect(mock.discardMutation).not.toHaveBeenCalled();

  await fireEvent.click(review.getByRole("button", { name: "Restore" }));
  expect(mock.enqueuePolicyRestore).toHaveBeenCalledWith(
    expect.objectContaining({ ...old, version: 2 }),
    latest,
    { href: "/decide/preferences" },
  );
  expect(mock.discardMutation).toHaveBeenCalledWith("old-restore");
});
