// @vitest-environment jsdom
import { get } from "svelte/store";
import { afterEach, describe, expect, it, vi } from "vitest";
const mocks = vi.hoisted(() => ({
  fetch: vi.fn(),
  onChange: null,
  replaceAgentRegistry: vi.fn(),
  markAgentDirectoryRead: vi.fn(),
}));
vi.mock("$lib/coreClient", () => ({ coreClient: { listAgents: mocks.fetch } }));
vi.mock("$lib/actorSession", () => ({
  replaceAgentRegistry: mocks.replaceAgentRegistry,
  markAgentDirectoryRead: mocks.markAgentDirectoryRead,
}));
vi.mock("$lib/liveWorkspaceEvents.js", () => ({
  liveAgentChanges: ({ onChange }) => {
    mocks.onChange = onChange;
    return () => {};
  },
  liveWorkspaceEvents: () => () => {},
}));
import {
  agentRoster,
  resetAgentRoster,
  startAgentRoster,
} from "../../src/lib/agentRoster.js";
afterEach(() => {
  resetAgentRoster();
  vi.useRealTimers();
  vi.restoreAllMocks();
});
describe("roster read admission", () => {
  it("debounces an event received during a slow read and pauses hidden-tab refreshes", async () => {
    vi.useFakeTimers();
    vi.spyOn(document, "hidden", "get").mockReturnValue(false);
    let finish;
    mocks.fetch
      .mockReset()
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      )
      .mockResolvedValue({ agents: [] });
    const stop = startAgentRoster("test");
    mocks.onChange();
    mocks.onChange();
    expect(mocks.fetch).toHaveBeenCalledTimes(1);
    finish({ agents: [] });
    await vi.advanceTimersByTimeAsync(799);
    expect(mocks.fetch).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(mocks.fetch).toHaveBeenCalledTimes(2);
    vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    mocks.onChange();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(mocks.fetch).toHaveBeenCalledTimes(2);
    vi.spyOn(document, "hidden", "get").mockReturnValue(false);
    document.dispatchEvent(new Event("visibilitychange"));
    expect(mocks.fetch).toHaveBeenCalledTimes(3);
    stop();
  });

  it("ignores late resolve or reject from a previous workspace after switching", async () => {
    mocks.replaceAgentRegistry.mockReset();
    mocks.markAgentDirectoryRead.mockReset();

    let resolveA;
    let rejectA;
    mocks.fetch
      .mockReset()
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveA = resolve;
          }),
      )
      .mockResolvedValueOnce({ agents: [{ id: "agent-b" }] });

    const stopA = startAgentRoster("ws-a");
    const stopB = startAgentRoster("ws-b");
    await Promise.resolve();
    await Promise.resolve();

    // Workspace B loaded cleanly.
    expect(get(agentRoster)).toMatchObject({
      workspace: "ws-b",
      agents: [{ id: "agent-b" }],
      status: "ready",
    });

    // Late resolution from Workspace A must not overwrite Workspace B.
    resolveA({ agents: [{ id: "agent-a" }] });
    await Promise.resolve();
    await Promise.resolve();

    expect(get(agentRoster)).toMatchObject({
      workspace: "ws-b",
      agents: [{ id: "agent-b" }],
      status: "ready",
    });
    expect(mocks.replaceAgentRegistry).not.toHaveBeenCalledWith(
      [{ id: "agent-a" }],
      "ws-a",
    );
    stopA();
    stopB();

    // Same isolation when a stale workspace fetch rejects after switching.
    mocks.replaceAgentRegistry.mockReset();
    mocks.markAgentDirectoryRead.mockReset();
    mocks.fetch
      .mockReset()
      .mockImplementationOnce(
        () =>
          new Promise((_, reject) => {
            rejectA = reject;
          }),
      )
      .mockResolvedValueOnce({ agents: [{ id: "agent-c" }] });

    const stopOld = startAgentRoster("ws-old");
    const stopNew = startAgentRoster("ws-new");
    await Promise.resolve();
    await Promise.resolve();

    rejectA(new Error("ws-old network error"));
    await Promise.resolve();
    await Promise.resolve();

    expect(get(agentRoster)).toMatchObject({
      workspace: "ws-new",
      agents: [{ id: "agent-c" }],
      status: "ready",
      error: "",
    });
    expect(mocks.markAgentDirectoryRead).not.toHaveBeenCalledWith("ws-old");
    stopOld();
    stopNew();
  });
});
