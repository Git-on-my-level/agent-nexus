import { describe, expect, it } from "vitest";

import {
  accessTabForHash,
  defaultAccessTab,
  normalizeAccessTab,
} from "../../src/lib/components/access/accessTabs.js";

describe("access tabs", () => {
  it("accepts tab ids and the former section names", () => {
    expect(normalizeAccessTab("machines")).toBe("machines");
    expect(normalizeAccessTab("Hosts")).toBe("machines");
    expect(normalizeAccessTab("requests")).toBe("pending");
    expect(normalizeAccessTab("nope")).toBe("");
    expect(normalizeAccessTab(null)).toBe("");
  });

  it("sends anchors from the CLI and agent pages to their tab", () => {
    expect(accessTabForHash("#host-requests")).toBe("pending");
    expect(accessTabForHash("#hosts")).toBe("machines");
    expect(accessTabForHash("#host-studio-m4")).toBe("machines");
    expect(accessTabForHash("#agents")).toBe("agents");
    expect(accessTabForHash("#people")).toBe("people");
    expect(accessTabForHash("")).toBe("");
  });

  it("opens where the reader is needed", () => {
    expect(defaultAccessTab({ pending: 2, hosts: 0, hostsReady: true })).toBe(
      "pending",
    );
    expect(defaultAccessTab({ pending: 0, hosts: 0, hostsReady: true })).toBe(
      "machines",
    );
    // A refused or failed host read is not "no machines".
    expect(defaultAccessTab({ pending: 0, hosts: 0, hostsReady: false })).toBe(
      "people",
    );
    expect(defaultAccessTab({ pending: 0, hosts: 3, hostsReady: true })).toBe(
      "people",
    );
  });
});
