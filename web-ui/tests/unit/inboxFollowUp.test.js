// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import DeskInboxShell from "../../src/lib/components/inbox/DeskInboxShell.svelte";
import { createInboxThreadsClient } from "../../src/lib/api/inboxThreads.js";
import { isNoteMode, setNoteMode } from "../../src/lib/composerMode.svelte.js";
import {
  chosenOptionIndex,
  decideBody,
  decisionOptions,
  expiryOf,
} from "../../src/lib/inboxDecisionModel.js";
import { overdueCue } from "../../src/lib/inboxFollowUp.js";
import { UNDO_WINDOW_MS } from "../../src/lib/inboxSendPolicy.js";
import {
  normalizeCounts,
  rowMeta,
  waitState,
} from "../../src/lib/inboxThreadModel.js";
import { waitReceipt } from "../../src/lib/inboxWaitReceipt.js";
import {
  KEY,
  claude,
  detailOf,
  fakeCore,
  flush,
  makeStore,
  thread,
} from "./inboxStoreFixtures.js";

const OPTIONS = [
  {
    id: "opt_a",
    label: "Public",
    value: "a",
    consequence: "Anyone can read it",
    reversibility: "irreversible",
  },
  {
    id: "opt_b",
    label: "LAN only",
    value: "b",
    recommended: true,
    reversibility: "reversible",
  },
];
const proposal = (extra = {}) => ({
  id: "a:0",
  kind: "proposal",
  inbox_item_id: "a",
  status: "open",
  title: "Scrape scope?",
  alternatives: OPTIONS,
  ...extra,
});
const FOLLOW_UP = {
  follow_up_pickup_due_at: "2026-12-30T10:15:00Z",
  follow_up_due_at: "2026-12-30T14:00:00Z",
};

/** A Desk core holding one open ask; `after` is the row each write returns. */
function desk(row, entries, after = {}) {
  const core = fakeCore([thread("a", { has_open_proposal: true, ...row })]);
  const reply = (kind) =>
    vi.fn(async () => {
      const t = { ...core.threads.get("a"), ...after[kind] };
      core.threads.set("a", t);
      return detailOf(t, entries);
    });
  core.client.get.mockImplementation(async () =>
    detailOf(core.threads.get("a"), entries),
  );
  core.client.reply = reply("reply");
  core.client.decide = reply("decide");
  core.client.note = reply("note");
  return core;
}
async function opened(core) {
  const store = makeStore(core);
  await store.refresh();
  store.select(KEY("a"));
  await flush();
  return store;
}

afterEach(() => {
  cleanup();
  localStorage.clear();
  setNoteMode(KEY("a"), false);
});

describe("where a send leaves the thread", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  async function send(store, run) {
    const sent = run();
    await flush();
    const optimistic = store.optimisticPatch(KEY("a"));
    const inbox = store.countFor("inbox");
    await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
    await sent;
    return {
      optimistic,
      inbox,
      banner: store.banner?.text ?? store.zeroNote?.text ?? store.toast?.text ?? "",
    };
  }

  it.each([false, undefined])(
    "keeps an ask in Inbox when supports_replies is %s",
    async (supports_replies) => {
      const store = await opened(desk({ supports_replies }, [proposal()]));
      const r = await send(store, () => store.actions.reply(KEY("a"), "Why?"));
      expect(r.optimistic.mailbox).toBe("inbox");
      expect(r.inbox).toBe(1);
      expect(r.banner).toBe("Reply saved — ask stays open in Inbox.");
      expect(store.ghost).toBeNull();
    },
  );

  it("moves a two-way follow-up to Waiting with its return timer", async () => {
    const core = desk({ supports_replies: true }, [proposal()], {
      reply: { mailbox: "waiting", turn: "needs_agent", ...FOLLOW_UP },
    });
    const store = await opened(core);
    const r = await send(store, () =>
      store.actions.reply(KEY("a"), "Why?", { returnAfterSeconds: 3600 }),
    );
    expect(r.optimistic.mailbox).toBe("waiting");
    expect(r.banner).toContain("Moved to Waiting (returns if no reply).");
    expect(core.client.reply.mock.calls[0][1].return_after_seconds).toBe(3600);
  });

  it("believes core over its own guess", async () => {
    const core = desk({ supports_replies: true }, [proposal()]);
    const store = await opened(core);
    const r = await send(store, () => store.actions.reply(KEY("a"), "Why?"));
    expect(r.optimistic.mailbox).toBe("waiting");
    expect(r.banner).toBe("Reply saved — ask stays open in Inbox.");
  });

  it("sends a free-form answer and a decision to Done and clears Inbox immediately", async () => {
    const done = { mailbox: "done", turn: "needs_agent" };
    const free = await opened(
      desk({}, [proposal({ alternatives: null })], { reply: done }),
    );
    const a = await send(free, () => free.actions.reply(KEY("a"), "Noon"));
    expect(a.optimistic.mailbox).toBe("done");
    expect(a.banner).toContain("Moved to Done.");
    expect(free.visibleRows).toEqual([]);
    expect(free.ghost).toBeNull();
    expect(free.selectedKey).toBe("");

    const core = desk({ proposal_revision: 3 }, [proposal()], { decide: done });
    const store = await opened(core);
    const b = await send(store, () =>
      store.actions.pick(KEY("a"), proposal(), 1, null, "After 5pm"),
    );
    expect(b.banner).toContain("Moved to Done.");
    expect(store.visibleRows).toEqual([]);
    expect(store.ghost).toBeNull();
    expect(store.selectedKey).toBe("");
    expect(core.client.decide.mock.calls[0][1]).toMatchObject({
      option_id: "opt_b",
      response_text: "LAN only",
      comment: "After 5pm",
      proposal_revision: 3,
    });
  });

  it("removes a resolved or decided item from Inbox immediately and advances to the next row", async () => {
    const core = fakeCore([
      thread("a", { has_open_proposal: true }),
      thread("b", { has_open_proposal: true }),
    ]);
    core.client.get.mockImplementation(async (id) =>
      detailOf(core.threads.get(id), [proposal({ id: `${id}:0`, inbox_item_id: id })]),
    );
    const store = makeStore(core);
    await store.refresh();
    store.select(KEY("a"));
    await flush();

    // Resolve moves immediately out of visibleRows without leaving a ghost row.
    const resolving = store.actions.resolve(KEY("a"));
    await flush();
    expect(store.visibleRows.map((r) => r.key)).toEqual([KEY("b")]);
    await resolving;
    expect(store.visibleRows.map((r) => r.key)).toEqual([KEY("b")]);
    expect(store.ghost).toBeNull();
    expect(store.selectedKey).toBe(KEY("b"));
    expect(store.toast?.text).toContain("Moved to Done.");
  });

  it("answers the revision on screen, not a newer one in the list", async () => {
    const core = desk({ proposal_revision: 1 }, [proposal()]);
    const store = await opened(core);
    store.patchRow(KEY("a"), { proposal_revision: 2 });
    await store.actions.pick(KEY("a"), proposal(), 0);
    expect(core.client.decide.mock.calls[0][1].proposal_revision).toBe(1);
  });

  it("drops a pick on a revised ask, keeps the comment and reloads", async () => {
    const core = desk({ proposal_revision: 1 }, [proposal()]);
    const store = await opened(core);
    core.client.decide.mockRejectedValue(
      Object.assign(new Error("changed"), { status: 409 }),
    );
    const reads = core.client.get.mock.calls.length;
    await store.actions.pick(KEY("a"), proposal(), 0, null, "Go");
    await flush();
    expect(store.pending[KEY("a")]).toBeUndefined();
    expect(store.picks).toEqual({});
    expect(store.drafts[KEY("a")]).toBe("Go");
    expect(store.banner.text).toMatch(/not recorded/);
    expect(await store.journal.pending("scope")).toEqual([]);
    expect(core.client.get.mock.calls.length).toBe(reads + 1);
  });

  it("saves a note without moving the thread, and Undo restores it as a note", async () => {
    const core = desk({ supports_replies: true }, [proposal()]);
    const store = await opened(core);
    const held = store.actions.note(KEY("a"), "Check with Sam");
    await flush();
    await store.actions.undo(KEY("a"));
    await held;
    expect(core.client.note).not.toHaveBeenCalled();
    expect(store.drafts[KEY("a")]).toBe("Check with Sam");
    expect(isNoteMode(KEY("a"))).toBe(true);

    const r = await send(store, () => store.actions.note(KEY("a"), "Sam ok"));
    expect(r.optimistic).toBeNull();
    expect(r.banner).toBe("Note saved. The agent was not woken.");
    expect(core.client.note).toHaveBeenCalledWith("a", {
      body: "Sam ok",
      request_key: expect.any(String),
    });
    expect(core.client.reply).not.toHaveBeenCalled();
  });
});

it("posts a note to its own route", async () => {
  const fetchFn = vi.fn(async () => new Response("{}"));
  await createInboxThreadsClient({ fetchFn }).note("t/1", { body: "x" });
  expect(fetchFn.mock.calls[0][0]).toBe("/inbox/threads/t%2F1/note");
  expect(fetchFn.mock.calls[0][1].method).toBe("POST");
});

describe("follow-up clocks and liveness", () => {
  it("words each overdue reason, only in the Inbox", () => {
    const row = { mailbox: "inbox", ...FOLLOW_UP };
    expect(overdueCue({ ...row, overdue_reason: "not_picked_up" }).text).toBe(
      "Not picked up in 15m",
    );
    const late = {
      ...row,
      overdue_reason: "no_answer",
      follow_up_picked_up_at: "2026-12-30T10:05:00Z",
    };
    expect(overdueCue(late).text).toBe("Picked up, no answer in 4h");
    expect(rowMeta(late).text).toBe("Picked up, no answer in 4h");
    expect(overdueCue({ ...late, mailbox: "done" })).toBeNull();
    expect(overdueCue(row)).toBeNull();
  });

  it("claims pickup only when core stamped it", () => {
    const row = {
      mailbox: "waiting",
      owner_agent: { ...claude, wake_state: "online_webhook" },
      ...FOLLOW_UP,
    };
    expect(waitState(row).head).toBe("Waiting for claude to pick it up");
    expect(waitReceipt(row).label).toBe("Not picked up yet");
    const picked = { ...row, follow_up_picked_up_at: "2026-12-30T10:05:00Z" };
    expect(waitReceipt(picked).label).toBe("Picked up");
  });

  it("counts FYI", () => {
    expect(normalizeCounts({ fyi: 4 }).fyi).toBe(4);
  });
});

describe("typed options", () => {
  it("reads Desk options and matches a string recommendation once", () => {
    const plain = OPTIONS.map((o) => ({ ...o, recommended: undefined }));
    const options = decisionOptions({
      alternatives: plain,
      recommendation: "LAN only",
      recommendation_why: "Smaller surface",
    });
    expect(options.map((o) => [o.id, o.recommended, o.why])).toEqual([
      ["opt_a", false, ""],
      ["opt_b", true, "Smaller surface"],
    ]);
    expect(chosenOptionIndex(options, { chosen_text: "b" })).toBe(1);
    expect(chosenOptionIndex(options, { option_id: "opt_a" })).toBe(0);
    expect(chosenOptionIndex(options, { chosen_text: "Other" })).toBe(-1);
  });

  it("leaves typed fields out when the ask has none", () => {
    const [ship] = decisionOptions({ proposals: ["Ship"] });
    const body = decideBody({}, ship, { requestKey: "k" });
    for (const field of ["option_id", "comment", "proposal_revision"])
      expect(body).not.toHaveProperty(field);
  });

  it("knows expiry from core's flag or the clock", () => {
    const at = "2026-12-30T10:00:00Z";
    const t = Date.parse(at);
    expect(expiryOf({ expires_at: at }, null, t - 1).expired).toBe(false);
    expect(expiryOf({ expires_at: at }, null, t).expired).toBe(true);
    expect(expiryOf({}, { expired: true }).expired).toBe(true);
    expect(expiryOf({}, {})).toBeNull();
  });
});

describe("on screen", () => {
  async function show(row, entries) {
    const core = desk(row, entries);
    const view = render(DeskInboxShell, {
      host: { client: core.client, principalKey: "reader" },
    });
    await waitFor(() =>
      expect(view.container.querySelector(".decision")).toBeTruthy(),
    );
    const $ = (selector) => view.container.querySelector(selector);
    return { core, view, $ };
  }

  it("draws the structured card with clamped prose and no repeat callout", async () => {
    const { view, $ } = await show({}, [
      proposal({
        situation: "Long context. ".repeat(60),
        recommendation: "LAN only",
        if_no_answer: "Stays off",
        expires_at: "2020-01-01T00:00:00Z",
        evidence: [{ label: "Host", value: "worker-1" }],
        lint_warnings: [{ code: "x", message: "One long paragraph" }],
      }),
      {
        id: "a:1",
        kind: "revise",
        body: "Narrowed the scope",
        proposal_revision: 2,
        actor: claude,
      },
      { id: "a:2", kind: "note", body: "Ask Sam", actor: { kind: "human" } },
    ]);
    expect($("[data-ask-recommendation]")).toBeNull();
    expect(view.container.querySelectorAll(".option-recommended")).toHaveLength(
      1,
    );
    expect(view.getByText("Anyone can read it")).toBeTruthy();
    expect(view.getByText("Irreversible")).toBeTruthy();
    expect(view.getByText("worker-1")).toBeTruthy();
    expect(view.getByText(/Stays off/)).toBeTruthy();
    expect(view.getByText("One long paragraph")).toBeTruthy();
    expect($("[data-ask-expired]").textContent).toContain("not approved");
    expect($("[data-component=RevisionItem]").textContent).toContain(
      "revision 2",
    );
    expect($("[data-note]").textContent).toContain("Ask Sam");

    expect($("[data-ask-prose]").classList.contains("is-clamped")).toBe(true);
    await fireEvent.click(view.getByRole("button", { name: "Show full text" }));
    expect($("[data-ask-prose]").classList.contains("is-clamped")).toBe(false);
    expect(view.getByRole("button", { name: "Show less" })).toBeTruthy();
  });

  it("offers a timer and a note only when the agent reads replies", async () => {
    const { core, view, $ } = await show({ supports_replies: true }, [
      proposal(),
    ]);
    expect($("[data-reply-notice]")).toBeNull();
    const timer = view.getByLabelText("Return if no reply in");
    expect(timer.value).toBe("14400");
    await fireEvent.change(timer, { target: { value: "86400" } });
    await fireEvent.input($("textarea"), { target: { value: "Why?" } });
    vi.useFakeTimers();
    try {
      await fireEvent.click(view.getByRole("button", { name: "Follow up" }));
      await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
      expect(core.client.reply.mock.calls[0][1].return_after_seconds).toBe(
        86400,
      );
      await fireEvent.click(view.getByRole("button", { name: "Note" }));
      await fireEvent.input($("textarea"), { target: { value: "Sam ok" } });
      await fireEvent.click(view.getByRole("button", { name: "Save note" }));
      await vi.advanceTimersByTimeAsync(UNDO_WINDOW_MS + 10);
      expect(core.client.note).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("offers Nudge, Wait longer and Decide now on an overdue follow-up", async () => {
    const { view, $ } = await show(
      {
        supports_replies: true,
        overdue_reason: "not_picked_up",
        has_open_proposal: false,
        ...FOLLOW_UP,
      },
      [proposal()],
    );
    expect($(".thread-row [data-overdue]").textContent).toBe(
      "Not picked up in 15m",
    );
    const notice = $("[data-component=OverdueNotice]");
    const press = (name) =>
      fireEvent.click(
        [...notice.querySelectorAll("button")].find(
          (b) => b.textContent.trim() === name,
        ),
      );
    await press("Nudge");
    expect(document.activeElement).toBe($("textarea"));
    await press("Decide now");
    expect(document.activeElement.getAttribute("role")).toBe("radio");
    await press("Wait longer");
    expect(view.getByText("Snooze until")).toBeTruthy();
  });

  it("opens the FYI mailbox from the rail", async () => {
    const { core, view, $ } = await show({}, [proposal()]);
    await fireEvent.click($('[data-mailbox="fyi"]'));
    await waitFor(() => expect(view.getByText("No FYI updates.")).toBeTruthy());
    expect(core.client.list).toHaveBeenCalledWith(
      expect.objectContaining({ mailbox: "fyi" }),
    );
  });
});
