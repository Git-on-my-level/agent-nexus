import { describe, expect, it } from "vitest";
import {
  agentLabel,
  ambiguousNames,
  hostHue,
  mentionHandle,
  parseAgentIdentity,
  shortHost,
} from "../../src/lib/agentIdentity.js";

describe("parseAgentIdentity", () => {
  it("strips a trailing ' on <host>' only when it is the known host", () => {
    expect(
      parseAgentIdentity({
        id: "actor:c1",
        display: "claude on omi-control-01",
        host: "omi-control-01",
      }),
    ).toEqual({
      id: "actor:c1",
      name: "claude",
      host: "omi-control-01",
      hostLabel: "omi-control-01",
      hostKind: "server",
      hostHue: hostHue("omi-control-01"),
      full: "claude on omi-control-01",
      handle: "claude.omi-control-01",
    });
    // A display that merely ends in "on <something else>" keeps its words.
    expect(
      parseAgentIdentity({ display: "lights on staging", host: "dev-laptop" })
        .name,
    ).toBe("lights on staging");
  });

  it("matches the host suffix case-insensitively", () => {
    expect(
      parseAgentIdentity({
        display: "Hermes on Dev-Laptop",
        host: "dev-laptop",
      }).name,
    ).toBe("Hermes");
  });

  it("splits a byline whose payload lost its host", () => {
    const id = parseAgentIdentity({ display: "hermes on omi-control-01" });
    expect([id.name, id.host]).toEqual(["hermes", "omi-control-01"]);
  });

  it("never splits a person's or the system's name", () => {
    expect(
      parseAgentIdentity({ display: "Ann on call", kind: "human" }).name,
    ).toBe("Ann on call");
    expect(parseAgentIdentity({ id: "system", display: "system" }).host).toBe(
      "",
    );
  });

  it("prefers an explicit name, roster fields and the server handle", () => {
    expect(
      parseAgentIdentity({
        actor_id: "actor:x",
        name: "codex",
        display_name: "codex on m1",
        host_slug: "m1",
        handle: "codex.m1",
      }),
    ).toMatchObject({
      id: "actor:x",
      name: "codex",
      host: "m1",
      handle: "codex.m1",
    });
  });

  it("falls back to the id without the actor: prefix", () => {
    expect(agentLabel({ id: "actor:pm" })).toBe("pm");
    expect(agentLabel(null)).toBe("agent");
  });
});

describe("shortHost", () => {
  it("drops generic suffixes and DNS tails", () => {
    expect(shortHost("workstation-pro-local")).toBe("workstation-pro");
    expect(shortHost("box.local")).toBe("box");
    expect(shortHost("build.tail1234.ts.net")).toBe("build");
    expect(shortHost("api.example.com")).toBe("api");
    expect(shortHost("omi-control-01")).toBe("omi-control-01");
    expect(shortHost("")).toBe("");
  });

  it("prefers a host display name that differs from the slug", () => {
    expect(shortHost("workstation-pro-local", "build-box")).toBe("build-box");
    expect(shortHost("dev-laptop", "DEV-LAPTOP")).toBe("dev-laptop");
  });
});

describe("same-name agents", () => {
  const roster = [
    { id: "a", display: "claude on m1", host: "m1" },
    { id: "b", display: "claude on m4", host: "m4" },
    { id: "c", display: "hermes on m1", host: "m1" },
  ];

  it("finds names that repeat across hosts", () => {
    expect([...ambiguousNames(roster)]).toEqual(["claude"]);
  });

  it("mentions a unique name bare and a repeated one with its host", () => {
    expect(mentionHandle(roster[2], roster)).toBe("hermes");
    expect(mentionHandle(roster[0], roster)).toBe("claude.m1");
  });
});
