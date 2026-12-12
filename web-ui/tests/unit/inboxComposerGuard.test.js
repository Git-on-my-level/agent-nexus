// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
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
import { inboxHarness } from "./inboxHarness.js";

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

  it("remembers the acknowledged owner per thread", () => {
    expect(recallOwner("ws|t1", "actor:z")).toEqual({
      owner: "actor:z",
      recipient: null,
    });
    rememberOwner("ws|t1", "actor:claude", claude);
    expect(recallOwner("ws|t1", "actor:z")).toEqual({
      owner: "actor:claude",
      recipient: claude,
    });
  });
});

describe("destination beside Send", () => {
  it("names workspace, actor and host, in that order", () => {
    const d = destinationSummary(claude, { workspace: "omi" });
    expect(d.parts.map((p) => p.kind)).toEqual(["workspace", "actor", "host"]);
    expect(d.label).toBe("omi · claude · box-a");
    expect(d.title).toBe("Sends to claude on box-a in omi");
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
});

function setup(draft = "") {
  const h = inboxHarness({ agents: [claude, codex] });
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
  async function moveOwner(owner) {
    h.store.applyDetail(key, {
      thread: { ...thread, owner_agent: owner },
      entries: [],
      agents: [claude, codex],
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
