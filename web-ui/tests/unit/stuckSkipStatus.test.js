// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";

/**
 * An older open tab marked saved work "Unknown saved operation". The unsent
 * list floats over the page, and each row keeps the text the reader wrote.
 */
const h = vi.hoisted(() => ({ retried: [], discarded: [] }));
vi.mock("$lib/mutationOutbox.js", async () => {
  const { writable } = await import("svelte/store");
  return {
    mutationOutbox: writable([]),
    mutationConfirmations: writable({}),
    retryMutation: vi.fn(async (key) => h.retried.push(key)),
    discardMutation: vi.fn(async (key) => h.discarded.push(key)),
    editMutation: vi.fn(),
  };
});

import UnsentIndicator from "../../src/lib/components/inbox/UnsentIndicator.svelte";
import MutationSendStatus from "../../src/lib/components/MutationSendStatus.svelte";
import { mutationOutbox } from "$lib/mutationOutbox.js";
import {
  olderTabKeys,
  UNKNOWN_OPERATION,
} from "../../src/lib/outboxOperations.js";

const stuck = (key, operation = "events.create") => ({
  key,
  target: `event:${key}`,
  operation,
  title: "Saved comment",
  href: "/events",
  text: "Who may publish?",
  state: "attention",
  failure: {
    message: "This response needs a correction before it can be sent.",
    detail: UNKNOWN_OPERATION,
  },
  request: { items: [] },
});

afterEach(() => {
  cleanup();
  olderTabKeys.set(new Set());
  mutationOutbox.set([]);
  h.retried.length = 0;
  h.discarded.length = 0;
});

it("keeps the saved message for work the reader wrote and offers retry", async () => {
  render(MutationSendStatus, { entry: stuck("c") });
  expect(document.querySelector("textarea").value).toBe("Who may publish?");
  expect(document.body.textContent).toContain(
    "An old tab of this app is blocking this",
  );
  await fireEvent.click(
    [...document.querySelectorAll("button")].find(
      (b) => b.textContent === "Retry send",
    ),
  );
  expect(h.retried).toEqual(["c"]);
});

it("floats the open list over the page and retries every stuck row at once", async () => {
  mutationOutbox.set([stuck("a"), stuck("b", "events.create")]);
  render(UnsentIndicator);
  const details = document.querySelector("[data-unsent-indicator]");
  details.open = true;
  await fireEvent(details, new Event("toggle", { bubbles: true }));
  const list = document.querySelector("[data-unsent-list]");
  // A floating layer (position: fixed beside its trigger), never page flow.
  expect(list.className).toContain("unsent-pop");
  expect(list.getAttribute("style")).toMatch(/left:.*bottom:/);
  await fireEvent.click(document.querySelector("[data-unsent-retry-all]"));
  expect(h.retried).toEqual(["a", "b"]);
});

it("shows old-tab help only for the affected row", () => {
  const refused = (key) => ({
    ...stuck(key),
    failure: { message: "1 skip: Inbox item not found" },
  });
  olderTabKeys.set(new Set(["bounced"]));
  const bounced = render(MutationSendStatus, { entry: refused("bounced") });
  const other = render(MutationSendStatus, { entry: refused("unrelated") });
  expect(bounced.container.textContent).toContain("An old tab");
  expect(other.container.textContent).not.toContain("An old tab");
  expect(other.container.textContent).toContain("Inbox item not found");
});
