import { describe, expect, it } from "vitest";

import {
  accessRequestFromInboxItem,
  describeGrantAuthority,
  grantConfirmTitle,
  grantPhrase,
  requestedGrants,
} from "../../src/lib/accessGrant.js";

describe("accessRequestFromInboxItem", () => {
  it("marks an item only when core says it is access-backed", () => {
    expect(
      accessRequestFromInboxItem({
        access_request_id: "areq_1",
        requested_grant: "auth-admin",
        requester_principal_id: "agent-fleet",
        requester_label: "fleet on build-runner",
      }),
    ).toEqual({
      requestId: "areq_1",
      grant: "access.admin",
      grants: ["access.admin"],
      requesterPrincipalId: "agent-fleet",
      requesterLabel: "fleet on build-runner",
    });
  });

  it("reads every requested grant, in display order", () => {
    const access = accessRequestFromInboxItem({
      access_request_id: "areq_2",
      requested_grant: "asks.answer_under_ruling",
      requested_grants: ["asks.answer_under_ruling", "asks.triage"],
    });
    expect(access.grants).toEqual(["asks.triage", "asks.answer_under_ruling"]);
  });

  it("leaves an ordinary review alone", () => {
    // Guessing from the id, kind or title would give an ordinary review the
    // grant controls, and core would reject every decision made on it.
    expect(
      accessRequestFromInboxItem({ id: "inbox:review:t:x:e", kind: "review" }),
    ).toBeNull();
    expect(accessRequestFromInboxItem(null)).toBeNull();
  });
});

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

  it("asks a question that names the principal and the grants", () => {
    expect(grantConfirmTitle({ who: "fleet", grants: ["asks.triage"] })).toBe(
      "Give fleet Triage and revise asks?",
    );
    expect(
      grantPhrase(requestedGrants({ grants: ["access.admin", "asks.triage"] })),
    ).toBe("Triage and revise asks and Manage agent access");
  });
});
