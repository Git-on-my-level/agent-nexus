// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const respondInboxItem = vi.fn();

vi.mock("$lib/coreClient.js", () => ({
  captureInboxResponseSender: vi.fn(() => respondInboxItem),
  createLocalMutationClient: vi.fn(),
}));

import { authenticatedAgent } from "$lib/authSession.js";
import { selectedActorId } from "$lib/actorSession.js";
import UnsentIndicator from "$lib/components/inbox/UnsentIndicator.svelte";
import {
  discardLegacyInboxWork,
  legacyInboxWork,
  recoverLegacyInboxWork,
  retryLegacyInboxSend,
} from "$lib/legacyInboxRecovery.js";
import { localWorkScope } from "$lib/localWorkScope.js";
import {
  clearPrincipalLocalWork,
  listLocalWork,
  saveLocalWork,
} from "$lib/localWorkStore.js";
import {
  currentOrganizationSlug,
  currentWorkspaceSlug,
  devActorMode,
} from "$lib/workspaceContext.js";

describe("legacyInboxRecovery", () => {
  beforeEach(async () => {
    localStorage.clear();
    respondInboxItem.mockReset();
    currentOrganizationSlug.set("acme");
    currentWorkspaceSlug.set("main");
    authenticatedAgent.set({ actor_id: "human:alex" });
    selectedActorId.set("human:alex");
    devActorMode.set(false);
    await clearPrincipalLocalWork(get(localWorkScope));
    await recoverLegacyInboxWork();
  });

  afterEach(async () => {
    cleanup();
    await clearPrincipalLocalWork(get(localWorkScope));
    authenticatedAgent.set(null);
    devActorMode.set(false);
    legacyInboxWork.set([]);
    localStorage.clear();
  });

  it("recovers persisted inbox-send records and replays them with the original idempotency key", async () => {
    const scope = get(localWorkScope);
    await saveLocalWork(scope, "inbox-send", "orig-key-1", {
      itemId: "inbox:ask-42",
      item: { title: "Approve deploy?" },
      identity: scope,
      request: {
        idempotency_key: "orig-key-1",
        response_text: "Ship after smoke passes.",
        outcome: "approve",
      },
      createdAt: Date.now(),
      state: "attention",
      failure: { message: "Workspace quota exceeded." },
    });
    await saveLocalWork(
      scope,
      "draft",
      "inbox:inbox:ask-42:reply",
      "Ship after smoke passes.",
    );

    await recoverLegacyInboxWork();
    const rows = get(legacyInboxWork);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      kind: "inbox-send",
      key: "orig-key-1",
      itemId: "inbox:ask-42",
      title: "Approve deploy?",
      text: "Ship after smoke passes.",
      href: "/o/acme/w/main/inbox/inbox%3Aask-42",
    });

    // A failed retry preserves the record and updates its failure message.
    respondInboxItem.mockRejectedValueOnce(new Error("Temporary 503"));
    await expect(retryLegacyInboxSend("orig-key-1")).rejects.toThrow(
      "Temporary 503",
    );
    expect(respondInboxItem).toHaveBeenCalledWith(
      "inbox:ask-42",
      expect.objectContaining({
        idempotency_key: "orig-key-1",
        response_text: "Ship after smoke passes.",
      }),
    );
    expect(get(legacyInboxWork)).toHaveLength(1);

    // A confirmed retry clears the persisted send and matching legacy draft.
    respondInboxItem.mockResolvedValueOnce({ status: "answered" });
    await retryLegacyInboxSend("orig-key-1");
    expect(respondInboxItem).toHaveBeenCalledTimes(2);
    expect(respondInboxItem.mock.calls[1][1].idempotency_key).toBe(
      "orig-key-1",
    );
    expect(get(legacyInboxWork)).toHaveLength(0);
    expect(await listLocalWork(scope, "inbox-send")).toEqual([]);
  });

  it("surfaces legacy reply drafts in UnsentIndicator and removes them only on explicit discard", async () => {
    const scope = get(localWorkScope);
    await saveLocalWork(
      scope,
      "draft",
      "inbox:ask-77:reply",
      "Hold off until the migration finishes.",
    );
    await recoverLegacyInboxWork();
    expect(get(legacyInboxWork)).toHaveLength(1);

    const { container, getByRole } = render(UnsentIndicator);
    const summary = container.querySelector("summary");
    expect(summary?.textContent).toContain("1 unsent");
    await fireEvent.click(summary);
    const details = container.querySelector("details");
    details.open = true;
    await fireEvent(details, new Event("toggle"));

    expect(container.textContent).toContain("Draft saved before this update");
    expect(
      container.querySelector('textarea[aria-label="Saved Inbox text"]')?.value,
    ).toBe("Hold off until the migration finishes.");
    expect(
      getByRole("link", { name: "Open in Inbox" }).getAttribute("href"),
    ).toBe("/o/acme/w/main/inbox/ask-77");

    await discardLegacyInboxWork(get(legacyInboxWork)[0]);
    expect(get(legacyInboxWork)).toHaveLength(0);
  });

  it("clears recovered work on sign-out so another reader never sees it", async () => {
    const scope = get(localWorkScope);
    await saveLocalWork(scope, "draft", "inbox:ask-99:reply", "Private answer");
    await recoverLegacyInboxWork();
    expect(get(legacyInboxWork)).toHaveLength(1);

    authenticatedAgent.set(null);
    await recoverLegacyInboxWork();
    expect(get(legacyInboxWork)).toEqual([]);
  });

  it("aborts a retry when the record was discarded before send", async () => {
    const scope = get(localWorkScope);
    await saveLocalWork(scope, "inbox-send", "discard-key-1", {
      itemId: "inbox:ask-50",
      identity: scope,
      request: {
        idempotency_key: "discard-key-1",
        response_text: "Never send after discard.",
        outcome: "approve",
      },
      createdAt: Date.now(),
      state: "attention",
    });
    await recoverLegacyInboxWork();
    await discardLegacyInboxWork(get(legacyInboxWork)[0]);
    const result = await retryLegacyInboxSend("discard-key-1");
    expect(result).toBeNull();
    expect(respondInboxItem).not.toHaveBeenCalled();
  });

  it("persists a fresh idempotency key before retry-as-new and reuses it on later retry", async () => {
    const scope = get(localWorkScope);
    const expiredAt = Date.now() - 30 * 24 * 60 * 60 * 1000;
    await saveLocalWork(scope, "inbox-send", "expired-key-1", {
      itemId: "inbox:ask-51",
      identity: scope,
      request: {
        idempotency_key: "expired-key-1",
        response_text: "Retry once with one persisted key.",
        outcome: "approve",
      },
      createdAt: expiredAt,
      state: "attention",
    });
    await recoverLegacyInboxWork();
    expect(get(legacyInboxWork)[0].expired).toBe(true);

    respondInboxItem.mockRejectedValueOnce(new Error("Network timeout"));
    await expect(
      retryLegacyInboxSend("expired-key-1", { asNew: true }),
    ).rejects.toThrow("Network timeout");
    const freshKey = respondInboxItem.mock.calls[0][1].idempotency_key;
    expect(freshKey).toBeTruthy();
    expect(freshKey).not.toBe("expired-key-1");
    expect(get(legacyInboxWork)[0].expired).toBe(false);

    respondInboxItem.mockResolvedValueOnce({ status: "answered" });
    // Even a stale caller passing asNew: true must reuse the fresh persisted key.
    await retryLegacyInboxSend("expired-key-1", { asNew: true });
    expect(respondInboxItem).toHaveBeenCalledTimes(2);
    expect(respondInboxItem.mock.calls[1][1].idempotency_key).toBe(freshKey);
    expect(get(legacyInboxWork)).toHaveLength(0);
  });
});
