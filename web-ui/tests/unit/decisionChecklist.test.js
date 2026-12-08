// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const scope = await vi.hoisted(async () => {
  const { writable } = await import("svelte/store");
  return { localWorkScope: writable("") };
});
vi.mock("$lib/localWorkScope.js", () => ({
  ...scope,
  canUseLocalWorkScope: (value) => Boolean(value),
}));
const store = vi.hoisted(() => {
  const records = new Map();
  return {
    records,
    localWorkPrincipal: () => "human",
    saveLocalWork: vi.fn((workScope, kind, target, value) => {
      const key = `${workScope}|${kind}|${target}`;
      if (value === null) records.delete(key);
      else records.set(key, value);
      return Promise.resolve();
    }),
    loadLocalWork: vi.fn(
      async (workScope, kind, target) =>
        records.get(`${workScope}|${kind}|${target}`) ?? null,
    ),
  };
});
vi.mock("$lib/localWorkStore.js", () => store);

import DecisionChecklist from "../../src/lib/components/decide/DecisionChecklist.svelte";
import {
  checklistDraftTarget,
  itemVerdicts,
  setItemVerdicts,
} from "../../src/lib/decisionChecklist.js";

const workScope = JSON.stringify(["org", "ws", "human", "actor"]);
const items = [
  { id: "pay", label: "Pay the vendor", recommendation: "approve" },
  { id: "hold-fee", label: "Hold the fee", recommendation: "hold" },
];

beforeEach(() => {
  store.records.clear();
  store.saveLocalWork.mockClear();
  setItemVerdicts("inbox-1", null);
  scope.localWorkScope.set(workScope);
});
afterEach(() => cleanup());

it("keeps an incomplete checklist in the workspace draft", async () => {
  const view = render(DecisionChecklist, { items, itemId: "inbox-1" });
  await fireEvent.click(view.getAllByRole("button", { name: /^approve/ })[0]);
  await fireEvent.input(view.getByLabelText("Note for Pay the vendor"), {
    target: { value: "Wire Friday" },
  });
  const key = `${workScope}|draft|${checklistDraftTarget("inbox-1")}`;
  await waitFor(() => {
    const saved = store.records.get(key);
    expect(saved?.chosen?.pay).toBe("approve");
    expect(saved?.notes?.pay).toBe("Wire Friday");
    expect(saved?.chosen?.["hold-fee"]).toBeUndefined();
  });
  expect(itemVerdicts("inbox-1")).toBeNull();
  view.unmount();

  const again = render(DecisionChecklist, { items, itemId: "inbox-1" });
  await waitFor(() => {
    expect(again.getByLabelText("Note for Pay the vendor").value).toBe(
      "Wire Friday",
    );
  });
  expect(
    again
      .getAllByRole("button", { name: /^approve/ })[0]
      .getAttribute("aria-pressed"),
  ).toBe("true");
});
