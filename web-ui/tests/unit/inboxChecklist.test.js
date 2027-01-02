// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createInboxThreadsClient } from "$lib/api/inboxThreads.js";
import DecisionBlock from "$lib/components/inbox/DecisionBlock.svelte";
import { deskReplyMode } from "$lib/inboxDestination.js";
import { decisionOptions } from "$lib/inboxDecisionModel.js";
import {
  checklistBody,
  checklistItems,
  pickedVerdicts,
  verdictCounts,
  withRecommended,
} from "$lib/inboxChecklist.js";
import { askImages, comparePair } from "$lib/inboxAttachments.js";
import { inboxHarness, KEY } from "./inboxHarness.js";

const items = [
  {
    id: "a",
    label: "Rotate logs",
    detail: "Weekly",
    consequence: "Less disk",
    recommended: "approve",
  },
  { id: "b", label: "Drop index", recommended: "defer" },
  { id: "c", label: "Add alert" },
];
const proposal = {
  kind: "proposal",
  id: "1:0",
  inbox_item_id: "1",
  status: "open",
  title: "Which changes?",
  proposal_revision: 2,
  recommendation: "Approve the safe ones",
  items,
};

describe("checklist rules", () => {
  it("keeps composer text and recommendations from answering a checklist", () => {
    expect(decisionOptions(proposal)).toEqual([]);
    expect(
      decisionOptions({ ...proposal, options: [{ id: "x", label: "X" }] }),
    ).toHaveLength(1);
    expect(deskReplyMode({ supports_replies: true }, [proposal])).toBe(
      "follow_up",
    );
    expect(deskReplyMode({}, [proposal])).toBe("record");
    expect(
      deskReplyMode({}, [{ ...proposal, items: [], recommendation: "" }]),
    ).toBe("answer");
  });

  it("applies recommendations over other picks and sends only known verdicts", () => {
    const rows = checklistItems(proposal);
    const picked = withRecommended(rows, { a: "reject", c: "reject" });
    expect(picked).toEqual({ a: "approve", b: "defer", c: "reject" });
    expect(pickedVerdicts(rows, { ...picked, c: "maybe", old: "approve" })).toEqual({
      a: "approve",
      b: "defer",
    });
    expect(verdictCounts(picked)).toBe("1 approved, 1 deferred, 1 rejected");
    const body = checklistBody(proposal, picked, { requestKey: "k", note: "Hi" });
    expect(body).toMatchObject({
      inbox_item_id: "1",
      item_verdicts: picked,
      comment: "Hi",
      request_key: "k",
      proposal_revision: 2,
    });
    expect(body).not.toHaveProperty("response_text");
    expect(body).not.toHaveProperty("proposal_index");
  });
});

describe("DecisionBlock", () => {
  let n = 0;
  beforeEach(() => {
    URL.createObjectURL = vi.fn(() => `blob:image-${(n += 1)}`);
    URL.revokeObjectURL = vi.fn();
  });
  afterEach(cleanup);

  function show(entry, props = {}, attachment) {
    const h = inboxHarness();
    if (attachment) h.client.attachment = attachment;
    const key = h.show(
      { thread_id: "1", mailbox: "inbox", version: 1, proposal_revision: 2 },
      { entries: [entry] },
    );
    const view = render(DecisionBlock, {
      props: { entry, rowKey: key, now: Date.now(), ...props },
      context: h.context,
    });
    return { ...h, view };
  }

  it("submits once every item has a verdict, and shows the picks while sending", async () => {
    const { view, store, client } = show(proposal);
    const submit = () => view.getByRole("button", { name: /Submit verdicts/ });
    expect(submit().textContent).toBe("Submit verdicts (0/3)");
    expect(submit().disabled).toBe(true);
    expect(view.container.querySelectorAll('[aria-checked="true"]')).toHaveLength(0);
    expect(view.container.querySelectorAll(".verdicts .is-recommended")).toHaveLength(2);
    await fireEvent.click(view.getByText("Apply recommended"));
    expect(submit().textContent).toBe("Submit verdicts (2/3)");
    expect(submit().disabled).toBe(true);

    const last = view.getByRole("radiogroup", { name: "Add alert" });
    await fireEvent.keyDown(last.querySelector('[data-verdict="approve"]'), {
      key: "ArrowLeft",
    });
    expect(document.activeElement.dataset.verdict).toBe("reject");
    let answer;
    client.decide.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    store.setDraft(KEY("1"), "Careful");
    await fireEvent.click(submit());
    await waitFor(() => expect(client.decide).toHaveBeenCalledTimes(1));
    expect(client.decide.mock.calls[0]).toEqual([
      "1",
      expect.objectContaining({
        item_verdicts: { a: "approve", b: "defer", c: "reject" },
        comment: "Careful",
        proposal_revision: 2,
        request_key: expect.any(String),
      }),
    ]);
    const sealed = [...view.container.querySelectorAll("[data-sealed-verdict]")];
    expect(sealed.map((el) => el.textContent.trim())).toEqual([
      "Approved",
      "Deferred",
      "Rejected",
    ]);
    answer({ thread: { thread_id: "1", mailbox: "done" }, entries: [] });
    await waitFor(() => expect(store.itemVerdicts).toEqual({}));
  });

  it("reopens with the same picks when the ask changed, and starts over on a revision", async () => {
    const { view, client } = show(proposal);
    client.decide.mockRejectedValue(Object.assign(new Error("no"), { status: 409 }));
    client.get.mockResolvedValue({});
    await fireEvent.click(view.getByText("Apply recommended"));
    const last = view.getByRole("radiogroup", { name: "Add alert" });
    await fireEvent.click(last.querySelector('[data-verdict="approve"]'));
    await fireEvent.click(view.getByText("Submit verdicts (3/3)"));
    await waitFor(() => expect(client.decide).toHaveBeenCalled());
    await view.findByText("Submit verdicts (3/3)");
    await view.rerender({ entry: { ...proposal, proposal_revision: 3 } });
    view.getByText("Submit verdicts (0/3)");
  });

  it("renders sealed verdicts read-only", () => {
    const { view } = show(
      { ...proposal, status: "answered" },
      { decision: { item_verdicts: { a: "approve", b: "reject" } } },
    );
    const sealed = [...view.container.querySelectorAll("[data-sealed-verdict]")];
    expect(sealed.map((el) => el.textContent.trim())).toEqual([
      "Approved",
      "Rejected",
      "No verdict",
    ]);
    expect(view.queryByRole("radio")).toBeNull();
    expect(view.queryByText(/Submit verdicts/)).toBeNull();
  });

  const images = {
    ...proposal,
    items: [],
    attachments: [
      { id: "att_1", caption: "Old page", role: "before", url: "/v2/w/attachments/att_1" },
      { id: "att_2", role: "after", url: "/v2/w/attachments/att_2" },
      { id: "att_3", caption: "Logs", url: "/v2/w/attachments/att_3" },
    ],
  };

  it("loads images through the client, compares them and cycles the lightbox", async () => {
    const attachment = vi.fn(async () => new Blob(["x"]));
    const { view } = show(images, {}, attachment);
    const open = await view.findByRole("button", { name: "Open Before: Old page" });
    await waitFor(() => expect(view.container.querySelectorAll("img")).toHaveLength(3));
    // A refreshed entry with the same images must not load them again.
    await view.rerender({ entry: structuredClone(images) });
    expect(attachment).toHaveBeenCalledTimes(3);

    await fireEvent.click(view.getByText("Compare side by side"));
    expect(view.container.querySelectorAll("figure")).toHaveLength(2);
    await fireEvent.click(view.getByText("Compare side by side"));

    const behind = vi.fn();
    window.addEventListener("keydown", behind);
    open.focus();
    await fireEvent.click(open);
    const dialog = () => view.container.querySelector("dialog");
    expect(dialog().getAttribute("aria-label")).toBe("Before: Old page");
    await fireEvent.keyDown(document.body, { key: "ArrowLeft" });
    expect(dialog().getAttribute("aria-label")).toBe("Logs");
    await fireEvent.keyDown(document.body, { key: "ArrowRight" });
    await fireEvent.keyDown(document.body, { key: "ArrowRight" });
    expect(dialog().getAttribute("aria-label")).toBe("After: Image 2 of 3");
    await fireEvent.click(view.getByText("Full size"));
    view.getByText("Fit to screen");
    await fireEvent.keyDown(document.body, { key: "e" });
    await fireEvent.keyDown(document.body, { key: "Escape" });
    expect(dialog()).toBeNull();
    expect(behind).not.toHaveBeenCalled();
    window.removeEventListener("keydown", behind);

    view.unmount();
    expect(URL.revokeObjectURL).toHaveBeenCalledTimes(3);
  });

  it("offers a retry for an image that failed", async () => {
    const attachment = vi
      .fn(async () => new Blob(["x"]))
      .mockRejectedValueOnce(new Error("offline"));
    const { view } = show(
      { ...images, attachments: images.attachments.slice(0, 1) },
      {},
      attachment,
    );
    await view.findByText("Image unavailable");
    await fireEvent.click(view.getByText("Retry images"));
    await waitFor(() => expect(view.container.querySelector("img")).toBeTruthy());
  });
});

it("finds a pair only when both roles exist, and drops unknown roles", () => {
  const list = askImages({
    attachments: [{ id: "1", role: "after" }, { id: "2", role: "constructor" }, {}],
  });
  expect(list.map((i) => [i.id, i.role, i.badge])).toEqual([
    ["1", "after", "After"],
    ["2", "", ""],
  ]);
  expect(comparePair(list)).toBeNull();
  expect(comparePair([...list, { role: "before" }])).toEqual({ before: 2, after: 0 });
});

it("reads an image through the inbox prefix, path resolver and credentials", async () => {
  const fetchFn = vi.fn(async () => new Response("bytes"));
  const client = createInboxThreadsClient({
    basePrefix: "/ws/acme/app",
    resolvePath: (path) => `/proxy${path}`,
    headers: () => ({ authorization: "Bearer t" }),
    fetchFn,
  });
  const blob = await client.attachment("att_1");
  expect(blob.size).toBe(5);
  const [url, init] = fetchFn.mock.calls[0];
  expect(url).toBe("/proxy/ws/acme/app/attachments/att_1");
  expect(init.headers.get("authorization")).toBe("Bearer t");
});
