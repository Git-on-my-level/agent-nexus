// @vitest-environment jsdom
import { cleanup, render, fireEvent, waitFor } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import { createAttentionHost, externalLink } from "$lib/attentionHost.js";
import InboxShell from "$lib/components/inbox/InboxShell.svelte";
import { InboxThreadsStore } from "$lib/inboxThreadsStore.svelte.js";
import DeskInboxShell from "$lib/components/inbox/DeskInboxShell.svelte";
import { fakeCore, thread, detailOf } from "./inboxStoreFixtures.js";

afterEach(() => {
  cleanup();
  localStorage.clear();
});
function host(principalKey) {
  const { client } = fakeCore([thread("1")]);
  return { client, principalKey };
}

it("renders assurance on proposals and timeline entries, with safe evidence and a human correction hook", async () => {
  const h = host("reader");
  const entries = [
    {
      kind: "proposal",
      id: "p",
      title: "Approve?",
      answer: { assurance: "direct" },
    },
    {
      kind: "decision",
      id: "d",
      proposal_event_id: "p",
      chosen_text: "Yes",
      assurance: {
        level: "witnessed",
        evidence_url: "https://example.org/proof",
      },
    },
    {
      kind: "message",
      id: "m",
      body: "Update",
      assurance: "relayed",
      evidence_url: "javascript:alert(1)",
    },
    { kind: "message", id: "old", body: "Legacy" },
  ];
  h.client.get.mockResolvedValue(detailOf(thread("1"), entries));
  h.onCorrectAnswer = vi.fn();
  const view = render(DeskInboxShell, { host: h });
  await view.findByText("Verified human answer");
  expect(view.container.querySelectorAll("[data-assurance]")).toHaveLength(3);
  expect(view.getByText(/Witnessed relay/).querySelector("a").href).toBe(
    "https://example.org/proof",
  );
  expect(view.getByText(/Relayed by agent/).querySelector("a")).toBeNull();
  await fireEvent.click(view.getByText("Correct answer"));
  expect(h.onCorrectAnswer).toHaveBeenCalledWith(entries[2]);
  for (const url of [
    "//example.org",
    "data:text/html,test",
    "https://a:b@example.org",
  ])
    expect(externalLink(url)).toBeNull();
});

it("restores only this principal's reply after switching accounts", async () => {
  const a = host("a"),
    b = host("b");
  const view = render(DeskInboxShell, { host: a });
  const reply = () => view.container.querySelector('textarea[name="reply"]');
  await waitFor(() => expect(reply()).toBeTruthy());
  await fireEvent.input(reply(), { target: { value: "private draft" } });
  await view.rerender({ host: b });
  await waitFor(() => expect(reply()?.value).toBe(""));
  await view.rerender({ host: a });
  await waitFor(() => expect(reply()?.value).toBe("private draft"));
});

it("serializes recovery across stores and reuses the saved request key only for its owner", async () => {
  const a = host("owner"),
    b = host("other");
  const { store } = createAttentionHost(a);
  const { scope, key } = store.workspaces[0];
  const body = { body: "hello", request_key: "original" };
  await store.journal.record(scope, {
    action: "reply",
    workspaceKey: key,
    threadId: "1",
    body,
    createdAt: Date.now(),
  });
  await createAttentionHost(b).recover();
  expect(b.client.reply).not.toHaveBeenCalled();
  await Promise.all([
    createAttentionHost(a).recover(),
    createAttentionHost(a).recover(),
  ]);
  expect(a.client.reply).toHaveBeenCalledTimes(1);
  expect(a.client.reply).toHaveBeenCalledWith("1", body);
  expect(await createAttentionHost(a).store.journal.pending(scope)).toEqual([]);
});

it("respects a saved undo window and keeps a rejected send editable after reload", async () => {
  const h = host("reject");
  const session = createAttentionHost(h);
  const { store } = session;
  const { scope, key } = store.workspaces[0];
  const due = Date.now() + 4000;
  await store.journal.record(scope, {
    action: "reply",
    workspaceKey: key,
    threadId: "1",
    body: { body: "fix me", request_key: "held" },
    createdAt: Date.now(),
    holdUntil: due,
  });
  expect(await session.recover()).toBe(due);
  expect(h.client.reply).not.toHaveBeenCalled();
  store.now = () => due + 1;
  h.client.reply.mockRejectedValueOnce(new Error("Too long"));
  await session.recover();
  expect(store.pending["desk|1"][0].error).toBe("Too long");
  await store.actions.editFailed("desk|1", "held");
  expect(await store.journal.pending(scope)).toEqual([]);
  const view = render(DeskInboxShell, { host: h });
  await waitFor(() =>
    expect(view.container.querySelector('textarea[name="reply"]')?.value).toBe(
      "fix me",
    ),
  );
});

function deskAsk(entries = []) {
  const owner = {
    id: "agent-a",
    actor_kind: "agent",
    display: "Agent A",
    wake_state: "answer_only",
    lifecycle: "active",
  };
  const row = thread("1", {
    owner_agent: owner,
    has_open_proposal: true,
    open_inbox_item_id: "1",
  });
  const { client } = fakeCore([row]);
  const proposal = {
    kind: "proposal",
    id: "1:0",
    inbox_item_id: "1",
    status: "open",
    title: "What time?",
    alternatives: null,
  };
  const detail = {
    thread: row,
    entries: [proposal, ...entries],
    agents: [owner],
  };
  client.list.mockResolvedValue({
    threads: [row],
    counts: { inbox: 1 },
    agents: [owner],
    default_recipient_actor_id: "",
  });
  client.get.mockResolvedValue(detail);
  return { host: { client, principalKey: "human" }, detail, proposal };
}

it("answers an optionless ask in the composer and sends a follow-up reply to its owner", async () => {
  const { host, detail, proposal } = deskAsk();
  const answered = {
    ...detail,
    thread: {
      ...detail.thread,
      mailbox: "waiting",
      turn: "needs_agent",
      has_open_proposal: false,
      open_inbox_item_id: "",
    },
    entries: [
      { ...proposal, status: "answered" },
      {
        kind: "decision",
        id: "1:1",
        proposal_event_id: proposal.id,
        chosen_text: "Noon",
        assurance: "direct",
        actor: { kind: "human" },
      },
    ],
  };
  host.client.reply.mockResolvedValue(answered);
  const view = render(DeskInboxShell, { host });
  const input = await view.findByRole("textbox", { name: "Answer" });
  expect(view.container.querySelector('[aria-label="New thread"]')).toBeNull();
  expect(view.queryByText("New thread")).toBeNull();
  const send = view.getByRole("button", { name: "Answer" });
  expect(send.disabled).toBe(false);
  vi.useFakeTimers();
  try {
    for (const [i, body] of ["Noon", "Bring lunch"].entries()) {
      await fireEvent.input(input, { target: { value: body } });
      await fireEvent.click(send);
      await vi.advanceTimersByTimeAsync(4001);
      expect(host.client.reply).toHaveBeenNthCalledWith(
        i + 1,
        "1",
        expect.objectContaining({
          body,
          to_actor_id: "agent-a",
          request_key: expect.any(String),
        }),
      );
      expect(view.getByText("Verified human answer")).toBeTruthy();
      expect(view.getByRole("textbox", { name: "Reply" })).toBe(input);
      expect(send.disabled).toBe(false);
    }
  } finally {
    vi.useRealTimers();
  }
});

it.each(["relayed", "witnessed"])(
  "keeps a %s proposal actionable for a human correction without a host callback",
  async (assurance) => {
    const { host, proposal } = deskAsk([
      {
        kind: "decision",
        id: "1:1",
        proposal_event_id: "1:0",
        chosen_text: "Yes",
        assurance,
        can_correct: true,
      },
    ]);
    proposal.alternatives = [{ label: "Yes" }, { label: "No" }];
    const view = render(DeskInboxShell, { host });
    await fireEvent.click(await view.findByText("Correct answer"));
    expect(document.activeElement).toBe(
      view.getByRole("radio", { name: "Yes" }),
    );
    const no = view.getByRole("radio", { name: "No" });
    expect(no.disabled).toBe(false);
    await fireEvent.click(no);
    await waitFor(() =>
      expect(host.client.decide).toHaveBeenCalledWith(
        "1",
        expect.objectContaining({
          inbox_item_id: "1",
          response_text: "No",
          to_actor_id: "agent-a",
          request_key: expect.any(String),
        }),
      ),
    );
  },
);

function unifiedInbox({
  allDesk = false,
  fromList = false,
  options = false,
} = {}) {
  const { host, detail, proposal } = deskAsk([
    {
      kind: "decision",
      id: "1:1",
      proposal_event_id: "1:0",
      chosen_text: "Yes",
      assurance: "relayed",
      can_correct: true,
    },
  ]);
  if (options) proposal.alternatives = [{ label: "Yes" }, { label: "No" }];
  const other = fakeCore([thread("2")]);
  const workspaces = [
    { key: "desk", label: "Desk", client: host.client, deskEnabled: !fromList },
    {
      key: "other",
      label: "Other",
      client: other.client,
      deskEnabled: allDesk,
    },
  ];
  const store = new InboxThreadsStore({
    unified: true,
    workspaces,
    async listThreads() {
      return {
        threads: [
          { ...detail.thread, workspaceKey: "desk" },
          { ...thread("2"), workspaceKey: "other" },
        ],
        counts: { inbox: 2 },
        perWorkspace: {
          desk: { agents: detail.agents, desk_enabled: fromList },
          other: await other.client.list({ mailbox: "inbox" }),
        },
      };
    },
  });
  const roster = vi.spyOn(store, "ensureAllAgents");
  const view = render(InboxShell, { store, links: {} });
  return { view, store, roster };
}

it("keeps Desk replies with the owner", async () => {
  const { view, store, roster } = unifiedInbox();
  const input = await view.findByRole("textbox", { name: "Answer" });
  expect(input.placeholder).toBe("Answer this ask…");
  expect(view.getByRole("button", { name: "Answer" })).toBeTruthy();
  expect(view.container.querySelector(".composer-to").disabled).toBe(true);
  store.toOverride["desk|1"] = { id: "other-agent", pinned: true };
  expect(store.recipientFor("desk|1").id).toBe("agent-a");
  expect(view.queryByText("Mention")).toBeNull();
  await fireEvent.click(view.getByText("Correct answer"));
  expect(document.activeElement).toBe(input);
  await fireEvent.click(view.getByRole("button", { name: "More actions" }));
  expect(view.queryByText("Mark as unread")).toBeNull();
  expect(view.queryByText("Split off thread")).toBeNull();
  await fireEvent.keyDown(window, { key: "Escape" });

});

it("keeps preset Desk choices separate from replies and focuses them for correction", async () => {
  const { view } = unifiedInbox({ options: true, fromList: true });
  await fireEvent.click(await view.findByText("Correct answer"));
  expect(document.activeElement).toBe(view.getByRole("radio", { name: "Yes" }));
  expect(view.getByRole("textbox", { name: "Reply" }).placeholder).toBe(
    "Reply, or add a note to your choice…",
  );
  expect(view.getByRole("button", { name: "Reply" })).toBeTruthy();
  expect(view.container.querySelector(".composer-to").disabled).toBe(true);
});

it("hides every new-thread control and ignores C in an all-Desk unified inbox", async () => {
  const { view, store } = unifiedInbox({ allDesk: true });
  await view.findByRole("textbox", { name: "Answer" });
  expect(view.queryByText("New thread")).toBeNull();
  expect(view.queryByLabelText("New thread")).toBeNull();
  expect(view.queryByText("New")).toBeNull();
  await fireEvent.keyDown(window, { key: "c" });
  expect(store.modal).toBe("");
  expect(view.queryByRole("dialog")).toBeNull();
  await fireEvent.keyDown(window, { key: "?" });
  expect(view.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeTruthy();
  expect(view.queryByText("New thread")).toBeNull();
});

it("renders rail nav links, workspace scope switcher, sign-out, and header shortcuts toggle", async () => {
  const { store } = unifiedInbox({ allDesk: true });
  cleanup();
  const signOut = vi.fn();
  const view = render(InboxShell, {
    store,
    links: {
      more: [
        { label: "Dashboards", href: "/hosted/dashboards" },
        { label: "Account settings", href: "/hosted/settings" },
      ],
      signOut,
    },
  });
  await view.findByRole("textbox", { name: "Answer" });
  expect(view.getByRole("link", { name: "Dashboards" }).getAttribute("href")).toBe(
    "/hosted/dashboards",
  );
  expect(view.getByRole("link", { name: "Account settings" }).getAttribute("href")).toBe(
    "/hosted/settings",
  );
  expect(view.getByRole("group", { name: "Workspaces" })).toBeTruthy();
  await fireEvent.click(view.getByRole("button", { name: "Sign out" }));
  expect(signOut).toHaveBeenCalledOnce();
  await fireEvent.click(view.getByRole("button", { name: /Keyboard shortcuts/i }));
  expect(view.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeTruthy();
});
