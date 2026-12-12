// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { tick } from "svelte";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import ThreadComposer from "../../src/lib/components/inbox/ThreadComposer.svelte";
import ThreadReader from "../../src/lib/components/inbox/ThreadReader.svelte";
import {
  destinationSummary,
  forgetOwners,
  ownerChangeDecision,
  recallOwner,
  rememberOwner,
  rerouteGuardCopy,
} from "../../src/lib/inboxComposerGuard.js";
import { timelineClearance } from "../../src/lib/inboxComposerLayout.js";
import {
  isPinnedOverride,
  overrideId,
  pinnedOverride,
  resolveRecipient,
} from "../../src/lib/inboxRecipientFallback.js";
import { WS, inboxHarness } from "./inboxHarness.js";
import { authenticatedAgent } from "../../src/lib/authSession.js";

const NOW = Date.parse("2026-12-09T12:00:00Z");
const claude = {
  id: "actor:claude",
  display: "claude",
  host: "box-a",
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
};
const codex = {
  id: "actor:codex",
  display: "codex",
  host: "box-b",
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
};

beforeEach(() => forgetOwners());
afterEach(() => {
  cleanup();
  forgetOwners();
});

describe("ownerChangeDecision", () => {
  const base = {
    ackedOwnerId: "actor:claude",
    ownerId: "actor:codex",
    draft: "half a reply",
    previousRecipientId: "actor:claude",
  };

  it("guards an outside owner change while a draft waits", () => {
    expect(ownerChangeDecision(base)).toBe("guard");
  });

  it("accepts silently when nothing is at stake", () => {
    expect(ownerChangeDecision({ ...base, ownerId: "actor:claude" })).toBe(
      "none",
    );
    expect(ownerChangeDecision({ ...base, draft: "   " })).toBe("ack");
    expect(ownerChangeDecision({ ...base, userInitiated: true })).toBe("ack");
    expect(ownerChangeDecision({ ...base, overrideId: "actor:x" })).toBe("ack");
    expect(
      ownerChangeDecision({ ...base, previousRecipientId: "actor:codex" }),
    ).toBe("ack");
    expect(ownerChangeDecision({ ...base, ackedOwnerId: "" })).toBe("ack");
  });

  it("remembers the acknowledged owner per store and epoch", () => {
    const store = { epoch: 0 };
    expect(recallOwner(store, "ws|t1", "actor:z")).toEqual({
      owner: "actor:z",
      recipient: null,
    });
    rememberOwner(store, "ws|t1", "actor:claude", claude);
    expect(recallOwner(store, "ws|t1", "actor:z")).toEqual({
      owner: "actor:claude",
      recipient: claude,
    });
    // Another reader's store never sees it.
    expect(recallOwner({ epoch: 0 }, "ws|t1", "actor:z").owner).toBe("actor:z");
    // A cleared reader (epoch bump) forgets it.
    store.epoch = 1;
    expect(recallOwner(store, "ws|t1", "actor:z").owner).toBe("actor:z");
    store.epoch = 0;
    expect(recallOwner(store, "ws|t1", "actor:z").owner).toBe("actor:claude");
    // Sign-out / principal switch.
    forgetOwners();
    expect(recallOwner(store, "ws|t1", "actor:z").owner).toBe("actor:z");
  });
});

describe("destination beside Send", () => {
  it("names workspace, actor and host, in that order", () => {
    const d = destinationSummary(claude, { workspace: "ops" });
    expect(d.parts.map((p) => p.kind)).toEqual(["workspace", "actor", "host"]);
    expect(d.label).toBe("ops · claude · box-a");
    expect(d.title).toBe("Sends to claude on box-a in ops");
  });

  it("drops the workspace when only one is shown", () => {
    expect(destinationSummary(codex).label).toBe("codex · box-b");
    expect(destinationSummary(null).label).toBe("");
  });

  it("disambiguates the guard copy when names repeat across hosts", () => {
    const copy = rerouteGuardCopy(claude, {
      ...claude,
      id: "x",
      host: "box-c",
    });
    expect(copy.keep).toBe("Keep claude (box-a)");
    expect(copy.switchTo).toBe("Switch to claude (box-c)");
  });

  it("uses the compact host label, with the full host in the title", () => {
    const d = destinationSummary({ ...claude, host: "alex-notebook-pro" });
    expect(d.label).toBe("claude · notebook-pro");
    expect(d.title).toBe("Sends to claude on alex-notebook-pro");
  });

  it("keeps a host alias when one is set", () => {
    const d = destinationSummary({
      ...claude,
      host: "alex-notebook-pro",
      host_display: "Studio",
    });
    expect(d.parts.at(-1)).toEqual({ kind: "host", text: "Studio" });
  });

  it("grows compact guard hosts apart until they differ", () => {
    const copy = rerouteGuardCopy(
      { ...claude, host: "alices-notebook-pro" },
      { ...claude, id: "x", host: "bobs-notebook-pro" },
    );
    expect(copy.keep).toBe("Keep claude (alices-notebook-pro)");
    expect(copy.switchTo).toBe("Switch to claude (bobs-notebook-pro)");
  });

  it("shortens long guard hosts that already differ", () => {
    const copy = rerouteGuardCopy(
      { ...claude, host: "alex-notebook-pro" },
      { ...claude, id: "x", host: "alex-desktop-tower" },
    );
    expect(copy.keep).toBe("Keep claude (notebook-pro)");
    expect(copy.switchTo).toBe("Switch to claude (desktop-tower)");
  });
});

function setup(draft = "", { agents = [claude, codex] } = {}) {
  const h = inboxHarness({ agents });
  const thread = {
    thread_id: "t1",
    subject: "Ship?",
    mailbox: "waiting",
    owner_agent: claude,
  };
  const key = h.show(thread);
  if (draft) h.store.setDraft(key, draft);
  const props = () => ({
    row: h.store.rowByKey(key),
    hasProposal: false,
    decisionVisible: true,
    onJump() {},
  });
  const view = render(ThreadComposer, { props: props(), context: h.context });
  async function moveOwner(owner, roster = agents) {
    h.store.perWorkspace = {
      ...h.store.perWorkspace,
      [WS]: { ...h.store.perWorkspace[WS], agents: roster },
    };
    h.store.applyDetail(key, {
      thread: { ...thread, owner_agent: owner },
      entries: [],
      agents: roster,
    });
    await view.rerender(props());
    await tick();
  }
  return { h, key, view, moveOwner };
}

describe("ThreadComposer reroute guard", () => {
  it("keeps the draft and its recipient when the owner changes mid-draft", async () => {
    const { h, key, view, moveOwner } = setup("Please hold the deploy");
    expect(h.store.recipientFor(key).id).toBe("actor:claude");
    await moveOwner(codex);

    const banner = view.container.querySelector("[data-reroute-guard]");
    expect(banner).not.toBeNull();
    expect(banner.textContent).toContain("Thread owner changed to codex");
    expect(h.store.drafts[key]).toBe("Please hold the deploy");
    // Never silently switched: the reply still goes to claude.
    expect(h.store.recipientFor(key).id).toBe("actor:claude");

    await fireEvent.click(view.getByRole("button", { name: "Keep claude" }));
    expect(view.container.querySelector("[data-reroute-guard]")).toBeNull();
    expect(h.store.recipientFor(key).id).toBe("actor:claude");
    expect(h.store.drafts[key]).toBe("Please hold the deploy");
  });

  it("switches to the new owner only when asked", async () => {
    const { h, key, view, moveOwner } = setup("Please hold the deploy");
    await moveOwner(codex);
    await fireEvent.click(
      view.getByRole("button", { name: "Switch to codex" }),
    );
    expect(h.store.recipientFor(key).id).toBe("actor:codex");
    expect(h.store.toOverride[key]).toBeUndefined();
    expect(h.store.drafts[key]).toBe("Please hold the deploy");
    expect(view.container.querySelector("[data-reroute-guard]")).toBeNull();
  });

  it("follows the owner silently when the box is empty", async () => {
    const { h, key, view, moveOwner } = setup("");
    await moveOwner(codex);
    expect(view.container.querySelector("[data-reroute-guard]")).toBeNull();
    expect(h.store.recipientFor(key).id).toBe("actor:codex");
  });

  it("pins the destination beside Send while typing", async () => {
    const { view } = setup("Draft");
    const dest = view.container.querySelector("[data-composer-dest]");
    expect(dest).not.toBeNull();
    expect(
      [...dest.querySelectorAll("[class^='dest-']")].map(
        (el) => el.textContent,
      ),
    ).toEqual(["claude", "box-a"]);
    expect(dest.getAttribute("title")).toContain("Sends to claude");
    // The send button and the destination share the composer box.
    const send = view.getByRole("button", { name: "Send" });
    expect(send.parentElement).toBe(dest.parentElement);
  });
});

describe("ThreadReader clearance", () => {
  it("reserves bottom room for the composer, more with an open decision", () => {
    const h = inboxHarness({ agents: [claude] });
    Object.assign(h.ui, { mobile: false, decisionVisible: true });
    const proposal = {
      id: "ask-1",
      kind: "proposal",
      status: "open",
      title: "Merge?",
      inbox_item_id: "i-1",
      actor: { id: "actor:claude", display: "claude", kind: "agent" },
      created_at: "2026-12-09T10:00:00Z",
      options: [{ label: "Merge", action: "answer", outcome: "answered" }],
    };
    h.show(
      {
        thread_id: "t9",
        subject: "Merge?",
        mailbox: "inbox",
        owner_agent: claude,
      },
      { entries: [proposal] },
    );
    const view = render(ThreadReader, {
      props: { now: NOW },
      context: h.context,
    });
    const scroll = view.container.querySelector(".thread-scroll");
    expect(Number(scroll.dataset.clearance)).toBe(
      timelineClearance({ chip: true }),
    );
    expect(scroll.style.paddingBottom).toBe(
      `${timelineClearance({ chip: true })}px`,
    );
    expect(scroll.style.scrollPaddingBottom).not.toBe("");
  });
});

describe("reroute guard with a truncated roster", () => {
  beforeEach(() => {
    localStorage.clear();
    authenticatedAgent.set({ actor_id: "human:alex" });
  });
  afterEach(() => authenticatedAgent.set(null));

  // A 100-agent roster page that does not list claude (A).
  const page = [
    codex,
    ...Array.from({ length: 99 }, (_, i) => ({
      id: `actor:bot-${i}`,
      display: `bot-${i}`,
      host: "farm",
      actor_kind: "agent",
      lifecycle: "active",
      wake_state: "online",
    })),
  ];

  it("Keep A resolves and sends strictly to A, never to the new owner", async () => {
    const { h, key, view, moveOwner } = setup("Hold the deploy", {
      agents: page,
    });
    expect(h.store.agentsFor(WS).some((a) => a.id === claude.id)).toBe(false);
    expect(h.store.recipientFor(key).id).toBe("actor:claude");
    await moveOwner(codex, page);
    expect(h.store.toOverride[key]).toMatchObject({
      id: "actor:claude",
      display: "claude",
      host: "box-a",
      pinned: true,
    });
    expect(h.store.recipientFor(key).id).toBe("actor:claude");
    await fireEvent.click(view.getByRole("button", { name: "Keep claude" }));
    expect(h.store.recipientFor(key).id).toBe("actor:claude");

    await fireEvent.click(view.getByRole("button", { name: "Send" }));
    // The reply is held for its Undo window; its frozen body is journaled.
    await waitFor(() => expect(h.store.pending[key]?.length).toBe(1));
    const body = h.store.pending[key][0].payload;
    expect(body.to_actor_id).toBe("actor:claude");
    expect(body.to_actor_id).not.toBe(codex.id);
  });

  it("a pinned A that is revoked blocks Send until a valid choice", async () => {
    const { h, key, view, moveOwner } = setup("Hold the deploy", {
      agents: page,
    });
    await moveOwner(codex, page);
    // The roster is read again (agents_changed) and now reports A revoked.
    h.client.list.mockImplementation(async () => ({
      threads: [],
      counts: {},
      agents: [...page, { ...claude, lifecycle: "revoked" }],
    }));
    h.store.invalidate([{ type: "agents_changed" }]);
    await h.store.ensureAllAgents(WS);
    await tick();
    const plan = h.store.recipientPlan(key);
    expect(plan.recipient).toBeNull();
    expect(plan.none).toBe(true);
    expect(plan.notice).toContain("claude can’t take replies now");
    expect(view.getByRole("button", { name: "Send" }).disabled).toBe(true);
    // A direct action call (⌘↵ path) refuses too: never defaults to B.
    await h.actions.reply(key, "Hold the deploy");
    expect(h.client.reply).not.toHaveBeenCalled();
    expect(h.store.drafts[key]).toBe("Hold the deploy");

    // An explicit choice of the new owner unblocks it.
    await fireEvent.click(
      view.getByRole("button", { name: "Switch to codex" }),
    );
    expect(h.store.recipientFor(key).id).toBe("actor:codex");
    expect(view.getByRole("button", { name: "Send" }).disabled).toBe(false);
  });
});

describe("resolveRecipient with a pinned descriptor", () => {
  const pinned = pinnedOverride(claude);

  it("pins a frozen copy of the fields resolution reads", () => {
    expect(Object.isFrozen(pinned)).toBe(true);
    expect(pinned).toEqual({ ...claude, pinned: true });
    expect(overrideId(pinned)).toBe("actor:claude");
    expect(overrideId("actor:x")).toBe("actor:x");
    expect(isPinnedOverride("actor:x")).toBe(false);
    expect(pinnedOverride(null)).toBe("");
  });

  it("resolves the pin even when the roster does not list it", () => {
    const plan = resolveRecipient({
      owner: codex,
      override: pinned,
      agents: [codex],
    });
    expect(plan.recipient.id).toBe("actor:claude");
    expect(plan.none).toBe(false);
  });

  it("prefers the roster's fresher copy, and blocks when unusable", () => {
    const revoked = { ...claude, lifecycle: "revoked" };
    const plan = resolveRecipient({
      owner: codex,
      override: pinned,
      agents: [codex, revoked],
    });
    expect(plan.recipient).toBeNull();
    expect(plan.reason).toBe("pinned");
    expect(plan.none).toBe(true);
    // A snapshot that was already archived blocks too, never falls to codex.
    expect(
      resolveRecipient({
        owner: codex,
        override: pinnedOverride({ ...claude, lifecycle: "archived" }),
        agents: [codex],
      }).recipient,
    ).toBeNull();
  });
});
