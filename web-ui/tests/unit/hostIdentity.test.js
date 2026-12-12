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
    expect(hostKind("davids-macbook-pro")).toBe("laptop");
    expect(hostKind("dev_thinkpad")).toBe("laptop");
    expect(hostKind("team.mba.local")).toBe("laptop");
    expect(hostKind("davidmacsudiom1s-mac-studio")).toBe("desktop");
    expect(hostKind("build-tower-2")).toBe("desktop");
    expect(hostKind("x", "Office iMac")).toBe("desktop");
  });

  it("reads everything else as a server", () => {
    expect(hostKind("omi-control-01")).toBe("server");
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
    for (const h of ["a", "omi-control-01", "davids-macbook-pro", ""]) {
      const hue = hostHue(h);
      expect(hue).toBeGreaterThanOrEqual(1);
      expect(hue).toBeLessThanOrEqual(8);
      expect(hostHue(h.toUpperCase())).toBe(hue);
    }
  });
});

describe("compactHost", () => {
  it("keeps a short host whole and cuts a long one to its tail", () => {
    expect(compactHost("omi-control-01")).toBe("omi-control-01");
    expect(compactHost("davids-macbook-pro")).toBe("macbook-pro");
    expect(compactHost("davids-macbook-air")).toBe("macbook-air");
    expect(compactHost("davidmacsudiom1s-mac-studio")).toBe("mac-studio");
    expect(compactHost("davids-macbook-pro.local")).toBe("macbook-pro");
  });

  it("uses a display alias that differs from the slug", () => {
    expect(compactHost("davids-macbook-pro", "Work laptop")).toBe(
      "Work laptop",
    );
    expect(compactHost("davids-macbook-pro", "davids-macbook-pro")).toBe(
      "macbook-pro",
    );
  });

  it("leaves shortHost unchanged for prose", () => {
    expect(shortHost("davids-macbook-pro")).toBe("davids-macbook-pro");
  });
});

describe("compactHostLabels", () => {
  it("grows colliding labels leftwards until they differ", () => {
    const labels = compactHostLabels([
      "alice-macbook-pro",
      "bob-macbook-pro",
      "davids-macbook-air",
      "omi-control-01",
    ]);
    expect(labels.get("alice-macbook-pro")).toBe("alice-macbook-pro");
    expect(labels.get("bob-macbook-pro")).toBe("bob-macbook-pro");
    expect(labels.get("davids-macbook-air")).toBe("macbook-air");
    expect(labels.get("omi-control-01")).toBe("omi-control-01");
  });

  it("reads agents, picker rows and host records", () => {
    const labels = compactHostLabels([
      { id: "a", display: "claude on davids-macbook-pro" },
      { agent: { id: "b", host: "davidmacsudiom1s-mac-studio" } },
      { slug: "x-build-runner-west", display_name: "Runner" },
    ]);
    expect(labels.get("davids-macbook-pro")).toBe("macbook-pro");
    expect(labels.get("davidmacsudiom1s-mac-studio")).toBe("mac-studio");
    expect(labels.get("x-build-runner-west")).toBe("Runner");
  });
});

describe("parseAgentIdentity", () => {
  it("adds the host's kind and hue and keeps hostLabel as before", () => {
    const id = parseAgentIdentity({ display: "claude on davids-macbook-air" });
    expect(id).toMatchObject({
      hostLabel: "davids-macbook-air",
      hostKind: "laptop",
      hostHue: hostHue("davids-macbook-air"),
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
