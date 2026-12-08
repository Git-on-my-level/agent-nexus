// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { tick } from "svelte";
import { get } from "svelte/store";
import { afterEach, expect, it, vi } from "vitest";

import DecideNavCount from "../../src/lib/components/decide/DecideNavCount.svelte";
import { selectedActorId } from "../../src/lib/actorSession.js";
import { readerScopeKey } from "../../src/lib/readerScope.js";
import { coreClient } from "$lib/coreClient";
import {
  briefStore,
  refreshBrief,
  withoutRulingProposal,
} from "../../src/lib/briefStore.js";
import {
  setCurrentOrganizationSlug,
  setCurrentWorkspaceSlug,
} from "../../src/lib/workspaceContext.js";

const harness = vi.hoisted(() => ({
  scope: () => "",
  inbox: [],
  events: [],
}));

vi.mock("$lib/liveWorkspaceEvents.js", () => ({
  liveInboxChanges: vi.fn(({ onChange }) => {
    const record = { scope: harness.scope(), stopped: false, onChange };
    harness.inbox.push(record);
    return () => {
      record.stopped = true;
    };
  }),
  liveWorkspaceEvents: vi.fn(({ onChange }) => {
    const record = { onChange };
    harness.events.push(record);
    return () => {};
  }),
}));

vi.mock("$lib/coreClient", () => ({
  coreClient: {
    getBrief: vi.fn(async () => ({ schema: "brief.v1" })),
  },
  captureInboxResponseSender: vi.fn(),
}));

harness.scope = readerScopeKey;

afterEach(() => {
  cleanup();
  harness.inbox.length = 0;
  harness.events.length = 0;
  vi.useRealTimers();
  vi.clearAllMocks();
  selectedActorId.set("");
  setCurrentOrganizationSlug("");
  setCurrentWorkspaceSlug("");
});

const rulingProposal = {
  ruling_id: "R-20261127-01",
  content_digest: "R-20261127-01@1234567890abcdef",
};
const decision = { rulingProposal };
const brief = { decisions: [decision] };

it.each(["active", "superseded", "revoked"])(
  "removes the matching proposal for a ruling with status %s",
  (status) => {
    const unrelated = [
      { kind: "ask" },
      { rulingProposal: { ...rulingProposal, ruling_id: "R-20261127-02" } },
    ];
    const snapshot = { decisions: [unrelated[0], decision, unrelated[1]] };
    const updated = withoutRulingProposal(snapshot, {
      ...rulingProposal,
      status,
    });
    expect(updated.decisions).toEqual(unrelated);
    expect(snapshot.decisions).toContain(decision);
  },
);

it.each([
  ["a different digest", { content_digest: "R-20261127-01@abcdef1234567890" }],
  ["a missing digest", { content_digest: undefined }],
  ["a missing ID", { ruling_id: undefined }],
  ["a proposed status", { status: "proposed" }],
  ["an unknown status", { status: "unknown" }],
])(
  "preserves the cached proposal for a receipt with %s",
  (_label, overrides) => {
    expect(
      withoutRulingProposal(brief, {
        ...rulingProposal,
        status: "revoked",
        ...overrides,
      }),
    ).toBe(brief);
  },
);

it("leaves a missing snapshot or receipt unchanged", () => {
  expect(
    withoutRulingProposal(null, { ...rulingProposal, status: "revoked" }),
  ).toBeNull();
  expect(withoutRulingProposal(brief, undefined)).toBe(brief);
});

it.each(["active", "revoked"])(
  "persists a ruling receipt with status %s before the refreshed brief arrives",
  async (status) => {
    vi.useFakeTimers();
    setCurrentOrganizationSlug("receipt");
    setCurrentWorkspaceSlug("brief");
    selectedActorId.set("reader");
    const ask = { ref: "inbox:keep", kind: "ask" };
    coreClient.getBrief.mockResolvedValueOnce({
      schema: "brief.v1",
      decisions: [
        ask,
        {
          ref: `ruling:${rulingProposal.ruling_id}`,
          kind: "ruling_proposal",
          ruling_proposal: rulingProposal,
        },
      ],
    });
    await refreshBrief();
    const { updatedAt } = get(briefStore());
    vi.setSystemTime(updatedAt + 1000);

    const read = Promise.withResolvers();
    coreClient.getBrief.mockReturnValueOnce(read.promise);
    const refreshing = refreshBrief({ ruling: { ...rulingProposal, status } });
    try {
      const { entries } = JSON.parse(
        window.sessionStorage.getItem("anx.workspace-views.v1"),
      );
      const cached = new Map(entries).get(`${readerScopeKey()}::brief.v1`);
      expect(cached.value.decisions.map(({ ref }) => ref)).toEqual([ask.ref]);
      expect(cached.at).toBe(updatedAt);
      expect(get(briefStore()).refreshing).toBe(true);
    } finally {
      read.resolve({ schema: "brief.v1", decisions: [ask] });
      await refreshing;
    }
  },
);

it("attaches the live brief subscription after a reader switch while the nav badge stays mounted", async () => {
  setCurrentOrganizationSlug("acme");
  setCurrentWorkspaceSlug("ops");
  selectedActorId.set("ada");
  const first = readerScopeKey();

  render(DecideNavCount, { workspace: "ops", enabled: true });
  await tick();

  expect(
    harness.inbox
      .filter((entry) => !entry.stopped)
      .map(({ scope, stopped }) => ({ scope, stopped })),
  ).toEqual([{ scope: first, stopped: false }]);

  selectedActorId.set("grace");
  const next = readerScopeKey();
  await tick();
  await Promise.resolve();

  expect(
    harness.inbox
      .filter((entry) => !entry.stopped)
      .map(({ scope, stopped }) => ({ scope, stopped })),
  ).toEqual([{ scope: next, stopped: false }]);
  expect(
    harness.inbox.some((entry) => entry.scope === first && entry.stopped),
  ).toBe(true);
});

it("bounds receipt-driven brief reads and coalesces inbox/event invalidations with a trailing read", async () => {
  vi.useFakeTimers();
  setCurrentOrganizationSlug("load");
  setCurrentWorkspaceSlug("brief");
  selectedActorId.set("load-reader");
  render(DecideNavCount, { workspace: "brief", enabled: true });
  await tick();
  await vi.advanceTimersByTimeAsync(0);
  coreClient.getBrief.mockClear();
  const event = harness.events.at(-1);
  const inbox = harness.inbox.at(-1);
  for (let i = 0; i < 60; i++) {
    event.onChange([{ type: "run_recorded" }]);
    inbox.onChange([]);
    await vi.advanceTimersByTimeAsync(1000);
  }
  expect(coreClient.getBrief).toHaveBeenCalledTimes(12);
  const before = coreClient.getBrief.mock.calls.length;
  event.onChange([{ type: "card_updated" }]);
  await vi.advanceTimersByTimeAsync(5000);
  expect(coreClient.getBrief.mock.calls.length).toBeGreaterThan(before);
  event.onChange([{ type: "card_updated" }]);
  cleanup();
  const stopped = coreClient.getBrief.mock.calls.length;
  await vi.advanceTimersByTimeAsync(10_000);
  expect(coreClient.getBrief.mock.calls.length).toBe(stopped);
});

it("refreshes confirmed actions immediately and follows invalidations during a slow read", async () => {
  vi.useFakeTimers();
  setCurrentOrganizationSlug("slow");
  setCurrentWorkspaceSlug("brief");
  selectedActorId.set("slow-reader");
  render(DecideNavCount, { workspace: "brief", enabled: true });
  await tick();
  await vi.advanceTimersByTimeAsync(0);
  coreClient.getBrief.mockClear();
  await refreshBrief();
  expect(coreClient.getBrief).toHaveBeenCalledTimes(1);
  let finish;
  coreClient.getBrief.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const event = harness.events.at(-1);
  event.onChange([{ type: "run_recorded" }]);
  await vi.advanceTimersByTimeAsync(5000);
  expect(coreClient.getBrief).toHaveBeenCalledTimes(2);
  event.onChange([{ type: "run_recorded" }]);
  await vi.advanceTimersByTimeAsync(10_000);
  expect(coreClient.getBrief).toHaveBeenCalledTimes(2);
  finish({ schema: "brief.v1" });
  await vi.advanceTimersByTimeAsync(1);
  expect(coreClient.getBrief).toHaveBeenCalledTimes(3);
});

it("refreshes a pending invalidation on return from a hidden tab", async () => {
  vi.useFakeTimers();
  setCurrentOrganizationSlug("hidden");
  setCurrentWorkspaceSlug("brief");
  selectedActorId.set("hidden-reader");
  render(DecideNavCount, { workspace: "brief", enabled: true });
  await tick();
  await vi.advanceTimersByTimeAsync(0);
  coreClient.getBrief.mockClear();
  harness.events.at(-1).onChange([{ type: "card_updated" }]);
  const visibility = vi.spyOn(document, "visibilityState", "get");
  visibility.mockReturnValue("hidden");
  document.dispatchEvent(new Event("visibilitychange"));
  await vi.advanceTimersByTimeAsync(1000);
  expect(coreClient.getBrief).not.toHaveBeenCalled();
  visibility.mockReturnValue("visible");
  document.dispatchEvent(new Event("visibilitychange"));
  await vi.advanceTimersByTimeAsync(0);
  expect(coreClient.getBrief).toHaveBeenCalledTimes(1);
  visibility.mockRestore();
});
