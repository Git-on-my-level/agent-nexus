// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it } from "vitest";

import ThreadHeader from "../../src/lib/components/inbox/ThreadHeader.svelte";
import ThreadRow from "../../src/lib/components/inbox/ThreadRow.svelte";
import {
  RECEIPT_TONES,
  activeRunLink,
  waitReceipt,
} from "../../src/lib/inboxWaitReceipt.js";
import { inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const owner = (extra = {}) => ({
  id: "actor:claude",
  display: "claude",
  host: "box-a",
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
  ...extra,
});
const waiting = (delivery, ownerExtra = {}) => ({
  thread_id: "t1",
  subject: "Ship it?",
  mailbox: "waiting",
  last_activity_at: "2026-12-09T11:50:00Z",
  owner_agent: owner(ownerExtra),
  delivery,
});

afterEach(() => cleanup());

describe("waitReceipt", () => {
  const cases = [
    [{ state: "queued" }, "queued", "Queued"],
    [{ state: "delivered" }, "delivered", "Delivered"],
    [
      {
        state: "running",
        wake_status: "claimed",
        started_at: "2026-12-09T11:58:00Z",
      },
      "working",
      "Working · 2m",
    ],
    [
      { state: "running", wake_status: "requested" },
      "elsewhere",
      "Agent busy elsewhere",
    ],
    [{ state: "mystery" }, "unavailable", "Status unavailable"],
    [{ state: "idle", retryable: true }, "idle", "Idle"],
    [{ state: "stalled", retryable: true }, "stalled", "Stalled"],
    [
      { state: "failed", failure_reason: "runtime_failed", retryable: true },
      "failed",
      "Failed",
    ],
    [
      {
        state: "failed",
        failure_reason: "runtime_auth_failed",
        target_host: "box-a",
      },
      "action",
      "Action needed on box-a",
    ],
  ];
  it.each(cases)("%j reads as %s", (delivery, kind, label) => {
    const r = waitReceipt(waiting(delivery), NOW);
    expect(r.kind).toBe(kind);
    expect(r.label).toBe(label);
  });

  it("an offline bridge needs a person on its host", () => {
    const r = waitReceipt(
      waiting({ state: "offline" }, { wake_state: "offline" }),
      NOW,
    );
    expect(r.kind).toBe("action");
    expect(r.label).toBe("Action needed on box-a");
  });

  it("keeps ordinary progress calm", () => {
    for (const kind of ["queued", "delivered", "elsewhere", "unavailable"])
      expect(RECEIPT_TONES[kind]).toBe("");
    expect(RECEIPT_TONES.working).toBe("ok");
    expect(RECEIPT_TONES.failed).toBe("danger");
  });

  it("carries the exact last-observed instant", () => {
    const r = waitReceipt(
      waiting({
        state: "running",
        wake_status: "claimed",
        started_at: "2026-12-09T11:58:00Z",
      }),
      NOW,
    );
    expect(r.observedAt).toBe("2026-12-09T11:58:00Z");
    expect(r.observed).not.toBe("");
    expect(r.title).toContain(`last observed ${r.observed}`);
    const none = waitReceipt(
      { mailbox: "waiting", delivery: { state: "queued" } },
      NOW,
    );
    expect(none.observedAt).toBe("");
    expect(none.title).toContain("not observed yet");
  });
});

describe("observed time is the delivery's own", () => {
  it("never shows a bridge check-in or the reader's reply as seen", () => {
    const r = waitReceipt(
      {
        ...waiting(
          { state: "delivered" },
          {
            last_signal_at: "2026-12-09T11:59:00Z",
            active_run: { id: "run-x", started_at: "2026-12-09T11:59:30Z" },
          },
        ),
        last_activity_at: "2026-12-09T11:59:59Z",
      },
      NOW,
    );
    expect(r.observedAt).toBe("");
    expect(r.title).toContain("not observed yet");
  });

  it("uses the newest of the wake's started_at and finished_at", () => {
    const r = waitReceipt(
      waiting({
        state: "idle",
        retryable: true,
        started_at: "2026-12-09T11:40:00Z",
        finished_at: "2026-12-09T11:45:00Z",
      }),
      NOW,
    );
    expect(r.observedAt).toBe("2026-12-09T11:45:00Z");
  });
});

describe("activeRunLink", () => {
  it("links only a run verified on this thread's wake", () => {
    const verified = waiting({
      state: "running",
      wake_status: "claimed",
      run_id: "run-7",
      target_actor_id: "actor:claude",
      started_at: "2026-12-09T11:58:00Z",
    });
    expect(activeRunLink(verified, NOW)).toEqual({
      runId: "run-7",
      agentId: "actor:claude",
    });
    expect(waitReceipt(verified, NOW).run).toEqual({
      runId: "run-7",
      agentId: "actor:claude",
    });
    // Busy elsewhere: a live run, but not this thread's.
    const elsewhere = waiting(
      { state: "running" },
      { active_run: { id: "run-other" } },
    );
    expect(activeRunLink(elsewhere, NOW)).toBeNull();
    expect(waitReceipt(elsewhere, NOW).run).toBeNull();
    // Working with no run id: nothing to link.
    expect(
      activeRunLink(waiting({ state: "running", wake_status: "claimed" }), NOW),
    ).toBeNull();
  });
});

describe("receipt in the reader and the list", () => {
  function shown(delivery, links = {}) {
    const h = inboxHarness();
    Object.assign(h.links, links);
    const key = h.show(waiting(delivery));
    return { h, row: h.store.rowByKey(key) };
  }

  it("ThreadHeader shows the pill with its timestamp and the run link", () => {
    const { h, row } = shown(
      {
        state: "running",
        wake_status: "claimed",
        run_id: "run-7",
        target_actor_id: "actor:claude",
        started_at: "2026-12-09T11:58:00Z",
      },
      {
        run: ({ agentId, runId }) => `/agents/${agentId}?run=${runId}#runs`,
      },
    );
    const view = render(ThreadHeader, {
      props: { row, now: NOW, variant: "status" },
      context: h.context,
    });
    const pill = view.container.querySelector("[data-receipt]");
    expect(pill.dataset.receipt).toBe("working");
    expect(pill.textContent).toContain("Working · 2m");
    expect(pill.getAttribute("title")).toContain("last observed");
    expect(pill.classList.contains("tone-danger")).toBe(false);
    const time = view.container.querySelector("time.receipt-observed");
    expect(time.getAttribute("datetime")).toBe("2026-12-09T11:58:00Z");
    const link = view.container.querySelector("[data-action='open-run']");
    expect(link.getAttribute("href")).toBe(
      "/agents/actor:claude?run=run-7#runs",
    );
  });

  it("falls back to the run ref route without a run link builder", () => {
    const { h, row } = shown({
      state: "running",
      wake_status: "claimed",
      run_id: "run-7",
      target_actor_id: "actor:claude",
    });
    const view = render(ThreadHeader, {
      props: { row, now: NOW, variant: "status" },
      context: h.context,
    });
    expect(
      view.container
        .querySelector("[data-action='open-run']")
        .getAttribute("href"),
    ).toBe("/r/run%3Arun-7");
  });

  it("does not link a queued thread", () => {
    const { h, row } = shown({ state: "queued" });
    const view = render(ThreadHeader, {
      props: { row, now: NOW, variant: "status" },
      context: h.context,
    });
    expect(view.container.querySelector("[data-action='open-run']")).toBeNull();
    expect(view.container.querySelector("[data-receipt]").textContent).toBe(
      "Queued",
    );
  });

  it("a waiting row carries the compact receipt", () => {
    const { h, row } = shown({
      state: "delivered",
      finished_at: "2026-12-09T11:55:00Z",
    });
    const view = render(ThreadRow, {
      props: { row, now: NOW },
      context: h.context,
    });
    const pill = view.container.querySelector("[data-receipt]");
    expect(pill.textContent).toBe("Delivered");
    expect(pill.className).toContain("is-compact");
    expect(pill.getAttribute("title")).toContain("last observed");
  });
});
