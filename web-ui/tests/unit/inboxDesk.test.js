// @vitest-environment jsdom
import { cleanup, render, fireEvent, waitFor } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import { createAttentionHost, externalLink } from "$lib/attentionHost.js";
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
