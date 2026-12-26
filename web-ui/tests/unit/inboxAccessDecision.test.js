import { describe, expect, it } from "vitest";

import {
  describeGrantAuthority,
  grantPhrase,
  requestedGrants,
} from "../../src/lib/accessGrant.js";

describe("describeGrantAuthority", () => {
  it("names the principal and what Manage agent access allows", () => {
    const copy = describeGrantAuthority({
      who: "fleet on build-runner",
      grant: "auth-admin",
    });
    expect(copy).toContain("fleet on build-runner");
    expect(copy).toContain("approve and revoke machines");
    expect(copy).toContain(
      "give other agents permissions, including Manage agent access",
    );
    expect(copy).toContain(
      "Principal and human invitation revocation still require a person",
    );
    expect(copy).toContain("audited");
  });

  it("describes ask grants without the administration caveat", () => {
    const copy = describeGrantAuthority({
      who: "grok-bot-pm",
      grants: ["asks.triage", "asks.answer_under_ruling"],
    });
    expect(copy).toContain("merge, reword and route");
    expect(copy).toContain("standing ruling");
    expect(copy).not.toContain("approve and revoke machines");
  });

  it("names a host only when the caller knows one", () => {
    expect(
      describeGrantAuthority({ who: "a", grant: "auth-admin" }),
    ).not.toContain("shared key on");
    expect(
      describeGrantAuthority({ who: "a", grant: "auth-admin", hostSlug: "h1" }),
    ).toContain("shared key on h1");
  });

  it("keeps an unknown grant visible instead of describing it as another", () => {
    const copy = describeGrantAuthority({ who: "a", grant: "secrets-read" });
    expect(copy).toContain("secrets-read");
    expect(copy).not.toContain("approve and revoke machines");
  });

  it("formats requested grant phrases in display order", () => {
    expect(
      grantPhrase(requestedGrants({ grants: ["access.admin", "asks.triage"] })),
    ).toBe("Triage and revise asks and Manage agent access");
  });
});
