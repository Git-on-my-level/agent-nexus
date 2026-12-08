import { describe, expect, it } from "vitest";

import { computeWorkspaceShellIdentity } from "../../src/lib/workspaceShellIdentity.js";

describe("computeWorkspaceShellIdentity", () => {
  it("prefers control plane display name and hides a machine-minted handle", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedAccount: {
        display_name: "Alex Example",
        email: "alex@example.com",
      },
      selectedActorName: "external.abc123",
      authenticatedAgent: { username: "external.abc123" },
    });
    expect(out.primaryLabel).toBe("Alex Example");
    expect(out.secondaryLabel).toBe("");
    expect(out.initials).toBe("AE");
  });

  it("uses email when display name missing", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedAccount: { email: "pat@example.com" },
      selectedActorName: "external.x",
      authenticatedAgent: { username: "external.x" },
    });
    expect(out.primaryLabel).toBe("pat@example.com");
    expect(out.secondaryLabel).toBe("");
  });

  it("keeps a person-chosen workspace username as secondary", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedAccount: { display_name: "Alex Example" },
      selectedActorName: "alex",
      authenticatedAgent: { username: "alex" },
    });
    expect(out.secondaryLabel).toBe("alex");
  });

  it("omits secondary when CP primary matches workspace username", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedAccount: { display_name: "same", email: "x@y.com" },
      selectedActorName: "same",
      authenticatedAgent: { username: "same" },
    });
    expect(out.primaryLabel).toBe("same");
    expect(out.secondaryLabel).toBe("");
  });

  it("falls back to core display when not hosted or no CP profile", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: false,
      hostedAccount: null,
      selectedActorName: "dev.actor",
      authenticatedAgent: { username: "dev.actor" },
    });
    expect(out.primaryLabel).toBe("dev.actor");
    expect(out.secondaryLabel).toBe("");
  });

  it("never labels anyone with a machine-minted handle", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedAccount: null,
      selectedActorName: "external.4f9a1c",
      authenticatedAgent: { username: "external.4f9a1c" },
    });
    expect(out.primaryLabel).toBe("You");
    expect(out.initials).not.toBe("E4");
  });

  it("stays quiet while the hosted account loads, never a stand-in name", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedSession: { phase: "loading", account: null },
      selectedActorName: "External user",
      authenticatedAgent: { username: "external.abc123" },
    });
    expect(out).toMatchObject({
      primaryLabel: "",
      initials: "",
      pending: true,
    });
  });

  it("reads the account from the hosted session once it resolves", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedSession: {
        phase: "authed",
        account: { display_name: "Alex Example" },
      },
      selectedActorName: "External user",
      authenticatedAgent: { username: "external.abc123" },
    });
    expect(out.primaryLabel).toBe("Alex Example");
  });

  it("never labels the reader with a placeholder like External user", () => {
    const out = computeWorkspaceShellIdentity({
      hostedMode: true,
      hostedSession: { phase: "unauthed", account: null },
      selectedActorName: "External user",
      authenticatedAgent: { username: "external.abc123" },
    });
    expect(out.primaryLabel).toBe("You");
  });
});
