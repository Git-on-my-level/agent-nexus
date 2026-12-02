// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/svelte";
import { writable } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  clearPrincipalLocalWork,
  saveLocalWork,
} from "../../src/lib/localWorkStore.js";

const coreClientMock = vi.hoisted(() => ({ setPrincipalGrants: vi.fn() }));
vi.mock("$lib/coreClient", () => ({ coreClient: coreClientMock }));
vi.mock("$lib/localWorkScope.js", () => ({
  localWorkScope: writable(
    JSON.stringify(["org", "workspace", "human", "actor"]),
  ),
  canUseLocalWorkScope: () => true,
}));

import { buildAccessDirectory } from "../../src/lib/accessDirectory.js";
import AgentAccessPanel from "../../src/lib/components/access/AgentAccessPanel.svelte";

const scope = JSON.stringify(["org", "workspace", "human", "actor"]);
const NOW = Date.parse("2026-11-05T12:00:00Z");
const ago = (ms) => new Date(NOW - ms).toISOString();

function hostWith(agents, slug = "grok-bot-vm-52282403") {
  return {
    id: `host-${slug}`,
    slug,
    discovered_adapters: ["codex"],
    excluded_names: [],
    agents: agents.map((agent) => ({
      id: `agent-${agent.name}`,
      handle: `${agent.name}.${slug}`,
      state: "idle",
      last_used_at: ago(6 * 60_000),
      grants: [],
      ...agent,
    })),
  };
}

function entryFor(name, agents) {
  const entries = buildAccessDirectory({ hosts: [hostWith(agents)], now: NOW });
  return entries.find((entry) => entry.name === name);
}

function conflict(current) {
  const error = new Error("conflict");
  error.status = 409;
  error.body = {
    error: {
      code: "grants_conflict",
      message: "changed",
      details: { current_grants: current },
    },
  };
  return error;
}

async function open(entry, props = {}) {
  const view = render(AgentAccessPanel, {
    entry,
    neighbours: { names: ["grok-bot-dev", "codex"], more: 86, total: 88 },
    canEdit: true,
    canArchive: true,
    now: NOW,
    ...props,
  });
  // The device draft settles before the boxes unlock.
  await waitFor(() =>
    expect(document.querySelector("[data-grant-options]").disabled).toBe(false),
  );
  return view;
}

function box(id) {
  return document.querySelector(
    `[data-grant-option="${id}"] input[type="checkbox"]`,
  );
}

function saveButton() {
  return screen
    .getAllByRole("button")
    .find((button) => button.hasAttribute("data-anx-save-shortcut"));
}

beforeEach(() => {
  coreClientMock.setPrincipalGrants.mockReset();
  coreClientMock.setPrincipalGrants.mockResolvedValue({});
});

afterEach(async () => {
  cleanup();
  vi.restoreAllMocks();
  await clearPrincipalLocalWork(scope, { broadcast: false });
});

describe("agent access panel", () => {
  it("names its one target and who else can claim the name", async () => {
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]));
    const dialog = screen.getByRole("dialog");
    expect(dialog.getAttribute("data-access-panel")).toBe(
      "grok-bot-pm.grok-bot-vm-52282403",
    );
    expect(screen.getByRole("heading", { name: "grok-bot-pm" })).toBeTruthy();
    expect(dialog.textContent).toContain("on grok-bot-vm-52282403");
    const notice = dialog.querySelector("[data-shared-key-notice]");
    expect(notice.textContent.replace(/\s+/g, " ")).toContain(
      "88 other agents run there, including grok-bot-dev, codex and 86 more",
    );
    // Every permission carries its plain-language effect and risk.
    const admin = dialog.querySelector('[data-grant-option="access.admin"]');
    expect(admin.textContent).toContain("Highest risk");
    const adminCopy = admin.textContent.replace(/\s+/g, " ");
    expect(adminCopy).toContain(
      "give other agents permissions, including Manage agent access.",
    );
    expect(adminCopy.match(/other agents/g)).toHaveLength(1);
    expect(
      dialog.querySelector('[data-grant-option="asks.triage"]').textContent,
    ).toContain("Moderate risk");
    expect(saveButton().textContent).toContain("Save for grok-bot-pm");
    expect(saveButton().disabled).toBe(true);
  });

  it("shows the change before saving and sends what it showed", async () => {
    const onsaved = vi.fn().mockResolvedValue(undefined);
    await open(
      entryFor("grok-bot-pm", [
        { name: "grok-bot-pm", grants: ["asks.answer_under_ruling"] },
      ]),
      { onsaved },
    );
    await fireEvent.click(box("asks.triage"));
    await fireEvent.click(box("asks.answer_under_ruling"));
    const diff = document.querySelector("[data-grant-diff]");
    expect(diff.textContent).toContain(
      "Changes for grok-bot-pm on grok-bot-vm-52282403",
    );
    expect(
      diff.querySelector('[data-diff-added="asks.triage"]'),
    ).not.toBeNull();
    expect(
      diff.querySelector('[data-diff-removed="asks.answer_under_ruling"]'),
    ).not.toBeNull();
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(coreClientMock.setPrincipalGrants).toHaveBeenCalledTimes(1),
    );
    const [id, body] = coreClientMock.setPrincipalGrants.mock.calls[0];
    expect(id).toBe("agent-grok-bot-pm");
    expect(body.grants).toEqual(["asks.triage"]);
    expect(body.expected_grants).toEqual(["asks.answer_under_ruling"]);
    expect(body.request_key).toBeTruthy();
    await waitFor(() =>
      expect(
        document.querySelector('[data-save-state="saved"]').textContent,
      ).toContain("Saved for grok-bot-pm"),
    );
    expect(onsaved).toHaveBeenCalled();
  });

  it("asks once more, by name and host, before giving Manage agent access", async () => {
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]));
    await fireEvent.click(box("access.admin"));
    await fireEvent.click(saveButton());
    expect(coreClientMock.setPrincipalGrants).not.toHaveBeenCalled();
    const confirm = document.querySelector("[data-admin-confirm]");
    const copy = confirm.textContent.replace(/\s+/g, " ");
    expect(copy).toContain(
      "Give grok-bot-pm on grok-bot-vm-52282403 Manage agent access?",
    );
    expect(copy).toContain("approve and revoke machines");
    expect(copy).toContain("read every private board and the access log");
    expect(copy).toContain("shared key on grok-bot-vm-52282403");
    await fireEvent.click(
      screen.getByRole("button", {
        name: "Give grok-bot-pm Manage agent access",
      }),
    );
    await waitFor(() =>
      expect(coreClientMock.setPrincipalGrants).toHaveBeenCalledTimes(1),
    );
    expect(coreClientMock.setPrincipalGrants.mock.calls[0][1].grants).toEqual([
      "access.admin",
    ]);
  });

  it("refuses Manage agent access for adapters but lets a held one go", async () => {
    await open(entryFor("codex", [{ name: "codex" }]));
    expect(document.querySelector("[data-adapter-notice]")).not.toBeNull();
    expect(box("access.admin").disabled).toBe(true);
    expect(box("asks.triage").disabled).toBe(false);
    cleanup();
    await open(
      entryFor("codex", [{ name: "codex", grants: ["access.admin"] }]),
    );
    expect(
      document.querySelector("[data-adapter-notice]").textContent,
    ).toContain("you can remove it here");
    expect(box("access.admin").disabled).toBe(false);
    await fireEvent.click(box("access.admin"));
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(coreClientMock.setPrincipalGrants).toHaveBeenCalledTimes(1),
    );
    // Removing needs no extra confirmation.
    expect(coreClientMock.setPrincipalGrants.mock.calls[0][1].grants).toEqual(
      [],
    );
  });

  it("on a 409 shows what changed, keeps the selection and re-reads", async () => {
    const onsaved = vi.fn().mockResolvedValue(undefined);
    coreClientMock.setPrincipalGrants.mockRejectedValueOnce(
      conflict(["asks.answer_under_ruling"]),
    );
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]), {
      onsaved,
    });
    await fireEvent.click(box("asks.triage"));
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(
        document.querySelector('[data-save-state="conflict"]'),
      ).not.toBeNull(),
    );
    expect(
      document.querySelector('[data-save-state="conflict"]').textContent,
    ).toContain("Someone changed grok-bot-pm’s permissions");
    expect(onsaved).toHaveBeenCalled();
    // The reader's change is replayed on top of what core now holds, so the
    // other person's grant is not quietly undone by the next save.
    expect(
      document.querySelector('[data-save-state="conflict"]').textContent,
    ).toContain("they gave Answer asks under a ruling");
    expect(box("asks.triage").checked).toBe(true);
    expect(box("asks.answer_under_ruling").checked).toBe(true);
    expect(
      document.querySelector('[data-diff-added="asks.triage"]'),
    ).not.toBeNull();
    expect(document.querySelector("[data-diff-removed]")).toBeNull();
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(coreClientMock.setPrincipalGrants).toHaveBeenCalledTimes(2),
    );
    expect(coreClientMock.setPrincipalGrants.mock.calls[1][1]).toMatchObject({
      grants: ["asks.triage", "asks.answer_under_ruling"],
      expected_grants: ["asks.answer_under_ruling"],
    });
  });

  it("retries an unconfirmed save with the same request key", async () => {
    coreClientMock.setPrincipalGrants.mockRejectedValueOnce(
      new Error("network down"),
    );
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]));
    await fireEvent.click(box("asks.triage"));
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(
        document.querySelector('[data-save-state="failed"]').textContent,
      ).toContain("Couldn’t confirm the save for grok-bot-pm"),
    );
    // Never a raw transport message.
    expect(document.body.textContent).not.toContain("network down");
    expect(saveButton().textContent).toContain("Try again");
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(coreClientMock.setPrincipalGrants).toHaveBeenCalledTimes(2),
    );
    const [first, second] = coreClientMock.setPrincipalGrants.mock.calls;
    expect(second[1].request_key).toBe(first[1].request_key);
  });

  it("re-reads a coded 5xx instead of treating it as a definitive refusal", async () => {
    const error = new Error("boom");
    error.status = 500;
    error.body = { error: { code: "internal_error", message: "boom" } };
    const onsaved = vi.fn().mockResolvedValue();
    coreClientMock.setPrincipalGrants.mockRejectedValueOnce(error);
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]), { onsaved });
    await fireEvent.click(box("asks.triage"));
    await fireEvent.click(saveButton());
    await waitFor(() =>
      expect(
        document.querySelector('[data-save-state="failed"]').textContent,
      ).toContain("Couldn’t confirm the save for grok-bot-pm"),
    );
    expect(document.body.textContent).not.toContain("Nothing was saved.");
    expect(document.body.textContent).not.toContain("boom");
    expect(onsaved).toHaveBeenCalledTimes(1);
  });

  it("is read-only for an agent reader and for unknown grants", async () => {
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]), {
      canEdit: false,
    }).catch(() => {});
    expect(document.querySelector("[data-grant-options]").disabled).toBe(true);
    expect(
      screen.getByRole("status").textContent.replace(/\s+/g, " "),
    ).toContain("Only a person can change");
    cleanup();
    const unknown = { ...entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]) };
    unknown.grants = null;
    render(AgentAccessPanel, { entry: unknown, canEdit: true, now: NOW });
    expect(
      document.querySelector("[data-grants-unknown-panel]"),
    ).not.toBeNull();
    expect(document.querySelector("[data-grant-options]").disabled).toBe(true);
  });

  it("restores an unsaved selection from the device", async () => {
    await saveLocalWork(scope, "draft", "grants:agent-grok-bot-pm", [
      "asks.triage",
    ]);
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]));
    await waitFor(() => expect(box("asks.triage").checked).toBe(true));
    expect(document.querySelector("[data-draft-restored]")).not.toBeNull();
  });

  it("archives after a confirmation that names the agent and host", async () => {
    const onarchive = vi.fn().mockResolvedValue(undefined);
    await open(entryFor("grok-bot-pm", [{ name: "grok-bot-pm" }]), {
      onarchive,
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Archive grok-bot-pm" }),
    );
    const confirm = document.querySelector(
      '[data-persona-archive-confirm="grok-bot-pm"]',
    );
    expect(confirm.textContent).toContain(
      "Archive grok-bot-pm on grok-bot-vm-52282403?",
    );
    expect(onarchive).not.toHaveBeenCalled();
    await fireEvent.click(
      [...confirm.querySelectorAll("button")].find(
        (button) => button.textContent.trim() === "Archive",
      ),
    );
    expect(onarchive).toHaveBeenCalledTimes(1);
  });
});
