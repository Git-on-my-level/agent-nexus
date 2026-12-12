import { describe, expect, it } from "vitest";
import {
  compactHost,
  compactHostLabels,
  hostHue,
  hostKind,
  parseAgentIdentity,
  shortHost,
} from "../../src/lib/agentIdentity.js";
import { paletteForSeed } from "../../src/lib/avatarModel.js";
import { workspaceStateLabel } from "../../src/lib/inboxThreadModel.js";

describe("hostKind", () => {
  it("reads laptops and desktops from generic device words", () => {
    expect(hostKind("alex-notebook-pro")).toBe("laptop");
    expect(hostKind("dev_thinkpad")).toBe("laptop");
    expect(hostKind("team.mba.local")).toBe("laptop");
    expect(hostKind("alex-dev-workstation")).toBe("desktop");
    expect(hostKind("build-tower-2")).toBe("desktop");
    expect(hostKind("x", "Office iMac")).toBe("desktop");
  });

  it("reads everything else as a server", () => {
    expect(hostKind("build-node-01")).toBe("server");
    expect(hostKind("ci-runner-7")).toBe("server");
    expect(hostKind("")).toBe("server");
    expect(hostKind(undefined)).toBe("server");
  });

  it("prefers the display name when one is set", () => {
    expect(hostKind("vm-0042", "Alex laptop")).toBe("laptop");
  });
});

describe("hostHue", () => {
  it("is a stable 1..8 per host, ignoring case", () => {
    for (const h of ["a", "build-node-01", "alex-notebook-pro", ""]) {
      const hue = hostHue(h);
      expect(hue).toBeGreaterThanOrEqual(1);
      expect(hue).toBeLessThanOrEqual(8);
      expect(hostHue(h.toUpperCase())).toBe(hue);
    }
  });
});

describe("compactHost", () => {
  it("keeps a short host whole and cuts a long one to its tail", () => {
    expect(compactHost("build-node-01")).toBe("build-node-01");
    expect(compactHost("alex-notebook-pro")).toBe("notebook-pro");
    expect(compactHost("alex-notebook-air")).toBe("notebook-air");
    expect(compactHost("alex-dev-workstation")).toBe("dev-workstation");
    expect(compactHost("alex-notebook-pro.local")).toBe("notebook-pro");
  });

  it("uses a display alias that differs from the slug", () => {
    expect(compactHost("alex-notebook-pro", "Work laptop")).toBe("Work laptop");
    expect(compactHost("alex-notebook-pro", "alex-notebook-pro")).toBe(
      "notebook-pro",
    );
  });

  it("leaves shortHost unchanged for prose", () => {
    expect(shortHost("alex-notebook-pro")).toBe("alex-notebook-pro");
  });
});

describe("compactHostLabels", () => {
  it("grows colliding labels leftwards until they differ", () => {
    const labels = compactHostLabels([
      "alice-notebook-pro",
      "bob-notebook-pro",
      "alex-notebook-air",
      "build-node-01",
    ]);
    expect(labels.get("alice-notebook-pro")).toBe("alice-notebook-pro");
    expect(labels.get("bob-notebook-pro")).toBe("bob-notebook-pro");
    expect(labels.get("alex-notebook-air")).toBe("notebook-air");
    expect(labels.get("build-node-01")).toBe("build-node-01");
  });

  it("reads agents, picker rows and host records", () => {
    const labels = compactHostLabels([
      { id: "a", display: "claude on alex-notebook-pro" },
      { agent: { id: "b", host: "alex-dev-workstation" } },
      { slug: "x-build-runner-west", display_name: "Runner" },
    ]);
    expect(labels.get("alex-notebook-pro")).toBe("notebook-pro");
    expect(labels.get("alex-dev-workstation")).toBe("dev-workstation");
    expect(labels.get("x-build-runner-west")).toBe("Runner");
  });

  it("tells apart hosts that share one alias by their slug", () => {
    const labels = compactHostLabels([
      { slug: "node-a", display_name: "Build box" },
      { slug: "node-b", display_name: "Build box" },
      { slug: "node-c", display_name: "Other box" },
    ]);
    expect(labels.get("node-a")).toBe("Build box (node-a)");
    expect(labels.get("node-b")).toBe("Build box (node-b)");
    expect(labels.get("node-c")).toBe("Other box");
  });

  it("suffixes an alias that matches another host's slug label", () => {
    const labels = compactHostLabels([
      { slug: "node-a", display_name: "box-b" },
      "box-b",
    ]);
    expect(labels.get("node-a")).toBe("box-b (node-a)");
    expect(labels.get("box-b")).toBe("box-b");
  });
});

describe("parseAgentIdentity", () => {
  it("adds the host's kind and hue and keeps hostLabel as before", () => {
    const id = parseAgentIdentity({ display: "claude on alex-notebook-air" });
    expect(id).toMatchObject({
      hostLabel: "alex-notebook-air",
      hostKind: "laptop",
      hostHue: hostHue("alex-notebook-air"),
    });
  });
});

describe("avatar palette", () => {
  it("never borrows warn or danger status colours", () => {
    const seen = new Set();
    for (let i = 0; i < 200; i++) {
      const { bg, fg } = paletteForSeed(`actor-${i}`);
      expect(bg).toMatch(/^avatar-tint-[1-8]$/);
      expect(`${bg} ${fg}`).not.toMatch(/warn|danger/);
      seen.add(bg);
    }
    expect(seen.size).toBe(8);
  });
});

describe("workspaceStateLabel", () => {
  it("shows the source's own state word and title", () => {
    expect(
      workspaceStateLabel({
        source: "cached",
        state_label: "paused",
        state_title: "Resumes on the next request",
      }),
    ).toEqual({ label: "paused", title: "Resumes on the next request" });
  });

  it("falls back to a neutral cached label", () => {
    expect(workspaceStateLabel({ source: "cached" })).toEqual({
      label: "cached",
      title: "Showing last known threads",
    });
    expect(workspaceStateLabel({ source: "live" }).label).toBe("");
    expect(workspaceStateLabel(undefined).label).toBe("");
  });
});
