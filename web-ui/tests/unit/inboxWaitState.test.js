// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it } from "vitest";

import ThreadHeader from "../../src/lib/components/inbox/ThreadHeader.svelte";
import { waitState } from "../../src/lib/inboxThreadModel.js";
import { inboxHarness } from "./inboxHarness.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const iso = (minutesAgo) => new Date(NOW - minutesAgo * 60_000).toISOString();
const claude = {
  id: "actor:claude",
  display: "claude",
  host: "dev-box",
  lifecycle: "active",
  wake_state: "online",
  active_run: null,
};
const revoked = { ...claude, lifecycle: "revoked" };

describe("waitState retryability", () => {
  it("offers Retry / Nudge only when core marks the wake retryable", () => {
    for (const [state, label] of [
      ["stalled", "Retry"],
      ["idle", "Nudge"],
    ]) {
      const ok = waitState(
        { owner_agent: claude, delivery: { state, retryable: true } },
        NOW,
      );
      expect(ok.retry).toBe(label);
      expect(ok.noRetry).toBeUndefined();

      const no = waitState(
        { owner_agent: claude, delivery: { state, retryable: false } },
        NOW,
      );
      expect(no.retry).toBeUndefined();
      expect(no.noRetry).toMatch(/reroute to another agent/);
    }
  });

  it("never offers Retry / Nudge for a revoked owner on stalled or idle", () => {
    for (const state of ["stalled", "idle"]) {
      const w = waitState(
        { owner_agent: revoked, delivery: { state, retryable: true } },
        NOW,
      );
      expect(w.retry).toBeUndefined();
      expect(w.noRetry).toBe(
        "claude's access was revoked — reroute to another agent",
      );
    }
  });

  it("keeps Retry for a locally stale run unless the owner is revoked", () => {
    const delivery = {
      state: "running",
      wake_status: "claimed",
      started_at: iso(50),
      stale_at: iso(5),
    };
    expect(waitState({ owner_agent: claude, delivery }, NOW).retry).toBe(
      "Retry",
    );
    expect(
      waitState({ owner_agent: revoked, delivery }, NOW).retry,
    ).toBeUndefined();
  });

  it("does not offer Retry wake on a failed wake for a revoked owner", () => {
    const w = waitState(
      {
        owner_agent: revoked,
        delivery: {
          state: "failed",
          failure_reason: "runtime_failed",
          retryable: true,
        },
      },
      NOW,
    );
    expect(w.retry).toBeUndefined();
  });
});

describe("waitState honest copy", () => {
  it("says the agent finished without replying when the wake completed", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: {
          state: "idle",
          wake_status: "completed",
          retryable: true,
          finished_at: iso(3),
        },
      },
      NOW,
    );
    expect(w).toMatchObject({
      head: "claude finished without replying",
      row: "finished without replying",
      retry: "Nudge",
    });
  });

  it("says busy elsewhere when a live run is not this thread's wake", () => {
    const completed = waitState(
      {
        owner_agent: claude,
        delivery: {
          state: "running",
          wake_status: "completed",
          run_id: "run-other",
          started_at: iso(1),
        },
      },
      NOW,
    );
    expect(completed).toMatchObject({
      head: "claude is busy elsewhere",
      row: "busy elsewhere",
      dot: "is-ring",
      elsewhere: true,
      reason: "Its last wake here finished without a reply.",
    });
    expect(completed.head).not.toMatch(/working/);

    const queued = waitState(
      {
        owner_agent: claude,
        delivery: { state: "running", wake_status: "requested" },
      },
      NOW,
    );
    expect(queued).toMatchObject({
      row: "busy elsewhere · queued",
      reason: "Your message is queued for its next run.",
    });
  });

  it("only says working for a run attributed to this thread's wake", () => {
    const w = waitState(
      {
        owner_agent: claude,
        delivery: {
          state: "running",
          wake_status: "claimed",
          started_at: iso(4),
          stale_at: iso(-41),
        },
      },
      NOW,
    );
    expect(w).toMatchObject({ head: "claude is working", row: "working 4m" });
  });

  it("says Status unavailable for a state it cannot read", () => {
    const unknown = waitState(
      {
        owner_agent: claude,
        delivery: { state: "mystery", reason: "Bridge status unknown" },
      },
      NOW,
    );
    expect(unknown).toMatchObject({
      head: "Status unavailable",
      row: "status unavailable",
      unavailable: true,
      reason: "Bridge status unknown",
    });
    const nothing = waitState(
      { owner_agent: { ...claude, wake_state: "" } },
      NOW,
    );
    expect(nothing).toMatchObject({
      head: "Status unavailable",
      unavailable: true,
    });
    expect(nothing.head).not.toMatch(/Delivered/);
  });
});

describe("ThreadHeader waiting status", () => {
  afterEach(() => cleanup());

  function header(owner, delivery) {
    const h = inboxHarness({ agents: [owner] });
    const key = h.show({
      thread_id: "t-wait",
      subject: "Waiting",
      mailbox: "waiting",
      owner_agent: owner,
      delivery,
    });
    const row = h.store.rowByKey(key) ?? {
      key,
      workspaceKey: "acme/omi",
      mailbox: "waiting",
      owner_agent: owner,
      delivery,
    };
    return render(ThreadHeader, {
      props: {
        row: { ...row, mailbox: "waiting", owner_agent: owner, delivery },
        now: NOW,
        variant: "status",
      },
      context: h.context,
    });
  }

  it("hides Nudge for a revoked owner and says why", () => {
    const view = header(revoked, { state: "idle", retryable: false });
    expect(
      view.container.querySelector('[data-action="retry-delivery"]'),
    ).toBeNull();
    expect(
      view.container.querySelector("[data-wait-no-retry]").textContent,
    ).toMatch(/access was revoked/);
  });

  it("shows Nudge when retryable", () => {
    const view = header(claude, { state: "idle", retryable: true });
    expect(
      view.container.querySelector('[data-action="retry-delivery"]')
        .textContent,
    ).toBe("Nudge");
  });

  it("renders busy elsewhere and status unavailable plainly", () => {
    const busy = header(claude, {
      state: "running",
      wake_status: "completed",
    });
    expect(
      busy.container.querySelector('[data-wait-state="elsewhere"]').textContent,
    ).toBe("claude is busy elsewhere");
    expect(busy.container.textContent).not.toMatch(/is working/);
    cleanup();
    const unknown = header(claude, { state: "mystery" });
    expect(
      unknown.container.querySelector('[data-wait-state="unavailable"]')
        .textContent,
    ).toBe("Status unavailable");
  });
});
