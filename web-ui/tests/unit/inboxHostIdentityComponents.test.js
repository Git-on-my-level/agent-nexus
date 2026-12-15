// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it, vi } from "vitest";

import HostTag from "../../src/lib/components/page/HostTag.svelte";
import AgentPicker from "../../src/lib/components/inbox/AgentPicker.svelte";
import ThreadComposer from "../../src/lib/components/inbox/ThreadComposer.svelte";
import ThreadReader from "../../src/lib/components/inbox/ThreadReader.svelte";
import ThreadRow from "../../src/lib/components/inbox/ThreadRow.svelte";
import ThreadList from "../../src/lib/components/inbox/ThreadList.svelte";
import AgentPickerInMenu from "./fixtures/AgentPickerInMenu.svelte";
import { WS, inboxHarness } from "./inboxHarness.js";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const agent = (id, name, host, wake_state = "online", extra = {}) => ({
  id,
  display: name,
  host,
  lifecycle: "active",
  wake_state,
  ...extra,
});

describe("HostTag", () => {
  it("shows the compact label, a tinted device glyph and the full slug", () => {
    const view = render(HostTag, { props: { host: "alex-notebook-pro" } });
    const tag = view.container.querySelector(".pg-tag");
    expect(tag.textContent.trim()).toBe("notebook-pro");
    expect(tag.getAttribute("title")).toBe("alex-notebook-pro");
    const glyph = tag.querySelector(".host-glyph");
    expect(glyph.getAttribute("data-host-kind")).toBe("laptop");
    expect(glyph.getAttribute("aria-hidden")).toBe("true");
    expect(glyph.getAttribute("style")).toMatch(
      /--host-tint: var\(--host-[1-8]\)/,
    );
  });

  it("puts a display alias and the slug in the tooltip", () => {
    const view = render(HostTag, {
      props: { host: "vm-0042", display: "Build box" },
    });
    const tag = view.container.querySelector(".pg-tag");
    expect(tag.textContent.trim()).toBe("Build box");
    expect(tag.getAttribute("title")).toBe("Build box · vm-0042");
  });

  it("keeps a long label's last token whole so truncation cuts the head", () => {
    const peers = new Map([["alice-notebook-pro", "alice-notebook-pro"]]);
    const view = render(HostTag, {
      props: { host: "alice-notebook-pro", peers },
    });
    // At 80px the head ellipsizes (min-width: 0) and the tail never shrinks
    // (flex: none), so "…-pro" stays readable.
    const tag = view.container.querySelector(".pg-tag");
    tag.style.maxWidth = "80px";
    expect(tag.querySelector(".pg-tag-head").textContent).toBe(
      "alice-notebook",
    );
    expect(tag.querySelector(".pg-tag-tail").textContent).toBe("-pro");
    expect(tag.querySelector(".pg-tag-text.is-split")).not.toBeNull();
  });

  it("orders dot, glyph, then text", () => {
    const view = render(HostTag, {
      props: { host: "build-node-01", dot: "accent", count: 2 },
    });
    const kids = [...view.container.querySelector(".pg-tag").children];
    expect(kids.map((k) => k.className.split(" ")[0])).toEqual([
      "pg-dot",
      "host-glyph",
      "pg-tag-text",
    ]);
  });
});

describe("AgentPicker", () => {
  function picker(agents, props = {}) {
    const h = inboxHarness({ agents });
    const onPick = vi.fn();
    const view = render(AgentPicker, {
      props: { agents, onPick, ...props },
      context: h.context,
    });
    return { view, onPick, h };
  }

  const fleet = [
    agent("c1", "claude", "alex-notebook-air"),
    agent("c2", "claude", "alex-dev-workstation"),
    ...Array.from({ length: 7 }, (_, i) =>
      agent(`l${i}`, `later${i}`, "build-node-01", "answer_only"),
    ),
  ];

  it("counts headers, folds Checks in later after five and unfolds on click", async () => {
    const { view } = picker(fleet);
    const heads = [...view.container.querySelectorAll(".picker-group")].map(
      (el) => el.textContent.replace(/\s+/g, " ").trim(),
    );
    expect(heads).toEqual(["Online · 2", "Checks in later · 7"]);
    expect(view.getAllByText(/^later\d$/)).toHaveLength(5);
    await fireEvent.click(view.getByRole("button", { name: /Show 2 more/ }));
    expect(view.getAllByText(/^later\d$/)).toHaveLength(7);
  });

  it("right-aligns strong compact host tags and filters on them", async () => {
    const { view } = picker(fleet);
    const tags = [...view.container.querySelectorAll(".picker-host .pg-tag")];
    expect(tags.every((t) => t.classList.contains("is-strong"))).toBe(true);
    expect(
      tags
        .map((t) => t.textContent.trim())
        .slice(0, 2)
        .sort(),
    ).toEqual(["dev-workstation", "notebook-air"]);
    const filter = view.getByRole("searchbox", { name: "Filter agents" });
    await fireEvent.input(filter, { target: { value: "workstation" } });
    const names = [...view.container.querySelectorAll(".picker-row")].map((r) =>
      r.querySelector(".picker-host").textContent.trim(),
    );
    expect(names).toEqual(["dev-workstation"]);
  });

  it("moves focus from the filter to the first row on ArrowDown", async () => {
    const { view } = picker(fleet);
    const filter = view.getByRole("searchbox", { name: "Filter agents" });
    // Focus lands a frame after mount, once the enclosing menu is placed.
    await vi.waitFor(() => expect(document.activeElement).toBe(filter));
    await fireEvent.keyDown(filter, { key: "ArrowDown" });
    expect(document.activeElement).toBe(
      view.container.querySelector(".picker-row"),
    );
  });

  it("lands on the first row, not the second, inside a menu", async () => {
    const h = inboxHarness({ agents: fleet });
    const view = render(AgentPickerInMenu, {
      props: { agents: fleet, onPick: vi.fn() },
      context: h.context,
    });
    await new Promise((resolve) => setTimeout(resolve));
    const filter = view.getByRole("searchbox", { name: "Filter agents" });
    filter.focus();
    await fireEvent.keyDown(filter, { key: "ArrowDown" });
    const rows = view.container.querySelectorAll(".picker-row");
    expect(rows.length).toBeGreaterThan(1);
    expect(document.activeElement).toBe(rows[0]);
  });

  it("says what to search when the server capped the roster", () => {
    const { view } = picker(fleet, { total: 240 });
    expect(view.getByText("Type to search all 240 agents")).toBeTruthy();
  });

  it("points an empty roster at Access", () => {
    const { view } = picker([]);
    expect(view.container.querySelector(".picker-empty").textContent).toMatch(
      /No agents yet\.\s*Connect one in Access\./,
    );
  });
});

function shownThread(h, owner, extra = {}) {
  const thread = {
    thread_id: "t1",
    subject: "Ship it",
    mailbox: "inbox",
    owner_agent: owner,
    ...extra,
  };
  const key = h.show(thread);
  return { ...thread, key, workspaceKey: WS };
}

describe("ThreadComposer roster warm-up", () => {
  it("warms the picker roster once idle and cancels on unmount", async () => {
    vi.useFakeTimers();
    const owner = agent("c1", "claude", "box-a");
    const h = inboxHarness({ agents: [owner] });
    h.store.ensureAllAgents = vi.fn(async () => {});
    const row = shownThread(h, owner);
    const props = {
      row,
      hasProposal: false,
      decisionVisible: false,
      onJump() {},
    };
    const view = render(ThreadComposer, { props, context: h.context });
    expect(h.store.ensureAllAgents).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(300);
    expect(h.store.ensureAllAgents).toHaveBeenCalledWith(WS);

    h.store.ensureAllAgents.mockClear();
    const again = render(ThreadComposer, { props, context: h.context });
    again.unmount();
    view.unmount();
    await vi.advanceTimersByTimeAsync(1000);
    expect(h.store.ensureAllAgents).not.toHaveBeenCalled();
  });
});

describe("ThreadReader in a cached workspace", () => {
  function reader(links = {}) {
    const h = inboxHarness();
    Object.assign(h.links, links);
    h.store.perWorkspace = { [WS]: { source: "cached", agents: [] } };
    const thread = { thread_id: "t1", subject: "Slow one", mailbox: "inbox" };
    h.store.rows = [{ ...thread, key: `${WS}|t1`, workspaceKey: WS }];
    h.store.selectedKey = `${WS}|t1`;
    return render(ThreadReader, {
      props: { now: Date.now() },
      context: h.context,
    });
  }

  it("says the workspace is slow while the thread loads", () => {
    const view = reader();
    expect(
      view.getByText("This workspace is slow to answer. Still trying…"),
    ).toBeTruthy();
  });

  it("uses the deployment's own wait copy when one is linked", () => {
    const view = reader({ workspaceWaitCopy: (key) => `Waking ${key}…` });
    expect(view.getByText(`Waking ${WS}…`)).toBeTruthy();
  });
});

describe("ThreadRow owner glyph", () => {
  function row(agents) {
    const h = inboxHarness({ agents });
    const thread = {
      thread_id: "t1",
      subject: "Ship it",
      mailbox: "inbox",
      owner_agent: agents[0],
      key: `${WS}|t1`,
      workspaceKey: WS,
    };
    return render(ThreadRow, {
      props: { row: thread, now: Date.now() },
      context: h.context,
    });
  }

  it("marks an owner whose name repeats on another machine", () => {
    const view = row([
      agent("c1", "claude", "alex-notebook-air"),
      agent("c2", "claude", "build-node-01"),
    ]);
    const glyph = view.container.querySelector(".thread-row-owner .host-glyph");
    expect(glyph?.getAttribute("data-host-kind")).toBe("laptop");
    expect(glyph?.getAttribute("aria-hidden")).toBe("true");
  });

  it("leaves a unique owner bare", () => {
    const view = row([
      agent("c1", "claude", "box-a"),
      agent("x", "codex", "box-b"),
    ]);
    expect(view.container.querySelector(".host-glyph")).toBeNull();
  });
});

describe("ThreadList error", () => {
  it("uses the shared error presentation with a Try again", async () => {
    const h = inboxHarness();
    h.store.error = "Core is unreachable.";
    h.store.refresh = vi.fn(async () => {});
    const view = render(ThreadList, {
      props: { now: Date.now() },
      context: h.context,
    });
    const alert = view.getByRole("alert");
    expect(alert.textContent).toMatch(/Threads didn’t load/);
    expect(alert.querySelector("br")).toBeNull();
    await fireEvent.click(view.getByRole("button", { name: "Try again" }));
    expect(h.store.refresh).toHaveBeenCalled();
  });
});
