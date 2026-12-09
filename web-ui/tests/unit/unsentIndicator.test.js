// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";

import UnsentIndicator from "../../src/lib/components/inbox/UnsentIndicator.svelte";
import { mutationOutbox } from "../../src/lib/mutationOutbox.js";

afterEach(() => {
  vi.useRealTimers();
  cleanup();
  mutationOutbox.set([]);
});

it("does not lay out send status while the unsent chip is closed", async () => {
  mutationOutbox.set([
    {
      key: "k1",
      target: "discussion:thread:composer",
      title: "Saved comment",
      href: "/o/acme/w/ops/inbox/thread-1",
      state: "pending",
      text: "Keep this comment",
    },
  ]);
  vi.useFakeTimers();
  render(UnsentIndicator);
  // A send that goes out within a moment never shows the chip.
  expect(document.querySelector("[data-unsent-indicator]")).toBeNull();
  await vi.advanceTimersByTimeAsync(2_000);
  expect(document.querySelector("[data-unsent-indicator]")).toBeTruthy();
  expect(document.querySelector("[data-mutation-state]")).toBeNull();
});

it("counts saved work without laying out a closed status card", () => {
  mutationOutbox.set([
    {
      key: "comment-key",
      target: "discussion:thread:composer",
      title: "Saved comment",
      href: "/inbox/thread-1",
      state: "attention",
      text: "Keep this comment",
    },
  ]);
  render(UnsentIndicator);
  expect(
    document.querySelector("[data-unsent-indicator] summary").textContent,
  ).toContain("1 unsent");
  expect(document.querySelector("[data-mutation-state]")).toBeNull();
});
