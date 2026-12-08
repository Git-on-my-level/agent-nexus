// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/svelte";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const pageStore = vi.hoisted(() => {
  let value = {
    url: new URL("http://localhost/o/acme/w/main/access"),
    params: {
      organization: "acme",
      workspace: "main",
    },
    data: {
      shellCapabilities: {
        mode: "hosted",
      },
    },
  };
  const subscribers = new Set();
  return {
    subscribe(fn) {
      subscribers.add(fn);
      fn(value);
      return () => subscribers.delete(fn);
    },
    setMode(mode) {
      value = { ...value, data: { shellCapabilities: { mode } } };
      for (const fn of subscribers) fn(value);
    },
    reset() {
      value = {
        url: new URL("http://localhost/o/acme/w/main/access"),
        params: {
          organization: "acme",
          workspace: "main",
        },
        data: {
          shellCapabilities: {
            mode: "hosted",
          },
        },
      };
      for (const fn of subscribers) fn(value);
    },
  };
});

const coreClientMock = vi.hoisted(() => ({
  listPrincipals: vi.fn(),
  listAuthAdmins: vi.fn(),
  grantAuthAdmin: vi.fn(),
  revokeAuthAdmin: vi.fn(),
  listInvites: vi.fn(),
  listAuthAudit: vi.fn(),
  createInvite: vi.fn(),
  listHosts: vi.fn(),
  listPendingHostEnrollments: vi.fn(),
  listHostEnrollmentTokens: vi.fn(),
  createHostEnrollmentToken: vi.fn(),
  revokeHostEnrollmentToken: vi.fn(),
  approveHostEnrollment: vi.fn(),
  denyHostEnrollment: vi.fn(),
  listAccessRequests: vi.fn(),
  approveAccessRequest: vi.fn(),
  denyAccessRequest: vi.fn(),
  getAccessSummary: vi.fn(),
}));

vi.mock("$app/stores", () => ({
  page: {
    subscribe: pageStore.subscribe,
  },
}));

/**
 * The page learns that a machine arrived from core's roster stream, so the
 * test needs to be able to fire it.
 */
const agentChangeListeners = vi.hoisted(() => new Set());

vi.mock("$lib/liveWorkspaceEvents.js", () => ({
  liveAgentChanges: ({ onChange }) => {
    agentChangeListeners.add(onChange);
    return () => agentChangeListeners.delete(onChange);
  },
  liveWorkspaceEvents: () => () => {},
  liveInboxChanges: () => () => {},
}));

vi.mock("$lib/coreClient", () => ({
  coreClient: coreClientMock,
}));

import { authenticatedAgent } from "../../src/lib/authSession.js";
import {
  pendingAccessCount,
  resetPendingAccessCount,
} from "../../src/lib/pendingAccessCount.js";
import AccessPage from "../../src/routes/o/[organization]/w/[workspace]/access/+page.svelte";

const PENDING = {
  id: "henr_1",
  user_code: "J6FA-N4XI",
  requested_slug: "workstation-a",
  os_user: "operator",
  hostname: "workstation-a.local",
  discovered_adapters: ["claude", "codex"],
  adoption_names: [],
  requesting_ip: "203.0.113.17",
  status: "pending",
  expires_at: new Date(Date.now() + 8 * 60_000).toISOString(),
  created_at: new Date().toISOString(),
};

/** The request row's "wants …" line, once it says Manage agent access. */
function findWants() {
  return waitFor(() => {
    const line = document.querySelector("[data-access-request-wants]");
    expect(line?.textContent?.replace(/\s+/g, " ")).toContain(
      "wants Manage agent access",
    );
    return line;
  });
}

/** Access is tabbed (People · Agents · Machines · Pending · Audit). */
async function openTab(name) {
  await fireEvent.click(
    await screen.findByRole("tab", { name: new RegExp(`^${name}`) }),
  );
}

const ACCESS_REQUEST = {
  id: "areq_1",
  principal_id: "agent-fleet",
  actor_id: "actor-fleet",
  username: "fleet.host-a",
  grant: "auth-admin",
  reason: "ship the release",
  status: "pending",
  created_at: new Date(Date.now() - 90_000).toISOString(),
  request_event_ref: "event:evt_1",
  inbox_item_id: "inbox_1",
};

describe("access page", () => {
  beforeEach(() => {
    pageStore.reset();
    authenticatedAgent.set({
      agent_id: "agent-human-admin",
      actor_id: "actor-human-admin",
      username: "admin@example.com",
      principal_kind: "human",
    });
    coreClientMock.listPrincipals.mockResolvedValue({
      principals: [],
      active_human_principal_count: 1,
    });
    coreClientMock.listAuthAdmins.mockResolvedValue({ admins: [] });
    coreClientMock.grantAuthAdmin.mockResolvedValue({});
    coreClientMock.revokeAuthAdmin.mockResolvedValue({});
    coreClientMock.listInvites.mockResolvedValue({ invites: [] });
    coreClientMock.listAuthAudit.mockResolvedValue({ events: [] });
    coreClientMock.createInvite.mockResolvedValue({ token: "oinv_123" });
    coreClientMock.listHosts.mockResolvedValue({ hosts: [] });
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [PENDING],
    });
    coreClientMock.createHostEnrollmentToken.mockResolvedValue({
      token: "htok_secret",
      enrollment_token: {
        id: "htok_watch",
        expires_at: new Date(Date.now() + 30 * 60_000).toISOString(),
      },
    });
    coreClientMock.revokeHostEnrollmentToken.mockResolvedValue({});
    coreClientMock.listHostEnrollmentTokens.mockResolvedValue({
      enrollment_tokens: [],
    });
    coreClientMock.approveHostEnrollment.mockResolvedValue({
      enrollment: { ...PENDING, status: "approved" },
    });
    coreClientMock.listAccessRequests.mockResolvedValue({ requests: [] });
    coreClientMock.approveAccessRequest.mockResolvedValue({});
    coreClientMock.denyAccessRequest.mockResolvedValue({});
    coreClientMock.getAccessSummary.mockResolvedValue({ pending_count: 0 });
  });

  afterEach(() => {
    cleanup();
    authenticatedAgent.set(null);
    resetPendingAccessCount();
    vi.clearAllMocks();
  });

  it("offers no agent invites and sends hosted people to Organizations", async () => {
    render(AccessPage, {
      props: { data: { outOfWorkspaceMode: "hosted", cliBaseUrl: "" } },
    });
    await openTab("People");
    const organizationsLink = await screen.findByRole("link", {
      name: /your account/i,
    });
    expect(coreClientMock.listInvites).toHaveBeenCalled();
    expect(screen.queryByLabelText("Kind")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Invite a person" }),
    ).toBeNull();
    expect(organizationsLink.getAttribute("href")).toBe("/");
  });

  it("invites a person with a human invite", async () => {
    pageStore.setMode("local");
    render(AccessPage, {
      props: { data: { outOfWorkspaceMode: "local", cliBaseUrl: "" } },
    });
    await openTab("People");
    const invite = await screen.findByRole("button", {
      name: "Invite a person",
    });
    await fireEvent.click(invite);
    await waitFor(() => {
      expect(coreClientMock.createInvite).toHaveBeenCalledWith({
        kind: "human",
      });
    });
    expect(await screen.findByText("oinv_123")).toBeTruthy();
  });

  it("lets a human cancel an approved ceremony awaiting completion", async () => {
    pageStore.setMode("local");
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [{ ...PENDING, status: "approved" }],
    });
    coreClientMock.denyHostEnrollment.mockResolvedValue({
      enrollment: { ...PENDING, status: "denied" },
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    expect(
      await screen.findByRole("button", {
        name: "Approved, awaiting completion",
      }),
    ).toHaveProperty("disabled", true);
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [],
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Cancel approval" }),
    );
    await waitFor(() => {
      expect(coreClientMock.denyHostEnrollment).toHaveBeenCalledWith("henr_1");
    });
    expect(coreClientMock.approveHostEnrollment).not.toHaveBeenCalled();
  });

  it("approves a host only after the code is confirmed", async () => {
    pageStore.setMode("local");
    render(AccessPage, {
      props: {
        data: {
          outOfWorkspaceMode: "local",
          cliBaseUrl: "http://127.0.0.1:8081",
        },
      },
    });
    expect(await screen.findByText("J6FA-N4XI")).toBeTruthy();
    expect(screen.getByText("203.0.113.17")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Approve…" }));
    expect(coreClientMock.approveHostEnrollment).not.toHaveBeenCalled();
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [],
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Codes match, approve" }),
    );
    await waitFor(() => {
      expect(coreClientMock.approveHostEnrollment).toHaveBeenCalledWith(
        "henr_1",
      );
    });
    expect(await screen.findByText(/Approved workstation-a/)).toBeTruthy();
    // With no machine yet, Machines carries the setup command.
    await openTab("Machines");
    expect(
      await screen.findByText(
        "anx --base-url 'http://127.0.0.1:8081' host enroll",
      ),
    ).toBeTruthy();
  });

  it("flips to Enrolled on the roster signal, with no poll of its own", async () => {
    /*
     * A machine that enrols with a token files no approval request, so the
     * page cannot learn about it from the pending list. Core publishes on the
     * agent-change hub when a headless enrollment completes, and this page
     * already holds that stream open for host cards — so the first machine
     * arrives on a signal, not on a timer, and nothing here reads the host or
     * token lists on a schedule.
     */
    coreClientMock.listHosts.mockResolvedValue({ hosts: [] });
    render(AccessPage, {
      props: {
        data: {
          outOfWorkspaceMode: "local",
          cliBaseUrl: "https://anx.example.test/o/acme/w/ops",
        },
      },
    });
    // Something is pending, so the page opens on Pending; setup is on Machines.
    await openTab("Machines");
    await screen.findByText("Connect an agent");
    const rosterReads = coreClientMock.listHosts.mock.calls.length;

    coreClientMock.listHosts.mockResolvedValue({
      hosts: [
        {
          id: "host_new",
          slug: "studio-m4",
          handle: "studio-m4",
          display_name: "studio-m4",
          agents: [],
          created_at: new Date().toISOString(),
          revoked_at: null,
        },
      ],
    });
    // The stream fires; the page reads the roster once, on the event.
    agentChangeListeners.forEach((fn) => fn());
    await waitFor(() =>
      expect(document.querySelector("[data-host-enrolled]")).toBeTruthy(),
    );
    expect(
      document.querySelector("[data-host-enrolled]").textContent,
    ).toContain("studio-m4");
    expect(coreClientMock.listHosts.mock.calls.length).toBe(rosterReads + 1);
  });

  it("says access is not yours to manage, once, when every read is refused", async () => {
    const refused = new Error("forbidden");
    refused.status = 403;
    for (const call of [
      "listHosts",
      "listPendingHostEnrollments",
      "listAccessRequests",
      "listHostEnrollmentTokens",
      "listAuthAdmins",
      "listPrincipals",
      "listInvites",
      "listAuthAudit",
    ]) {
      coreClientMock[call].mockRejectedValue(refused);
    }
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    expect(
      await screen.findByText(
        "Only workspace administrators can manage access.",
      ),
    ).toBeTruthy();
    // A refusal is an answer, not a fault, and the page must not then go on
    // to describe a workspace the reader was not allowed to see.
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByText("No machines enrolled yet")).toBeNull();
    expect(screen.queryByText("No people yet.")).toBeNull();
    expect(screen.queryByText("No access events yet.")).toBeNull();
    expect(
      screen.queryByText(/Last step: enroll the machine your agents run on/),
    ).toBeNull();
    expect(document.querySelector("[data-auth-admin]")).toBeNull();
    // No badge for a reader who could not act on the number anyway.
    await waitFor(() =>
      expect(get(pendingAccessCount)).toEqual({
        workspace: "main",
        count: null,
        forbidden: true,
      }),
    );
  });

  it("keeps a refused host read from claiming the workspace has no machines", async () => {
    const refused = new Error("forbidden");
    refused.status = 403;
    coreClientMock.listHosts.mockRejectedValue(refused);
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    // Pending requests still load, so this is not the all-refused case.
    expect(await screen.findByText("J6FA-N4XI")).toBeTruthy();
    expect(screen.queryByText("No machines enrolled yet")).toBeNull();
    expect(
      screen.queryByText(/Last step: enroll the machine your agents run on/),
    ).toBeNull();
  });

  it("treats a 401 as a failed read, not as a missing grant", async () => {
    // Telling a signed-out administrator they are not an administrator is
    // worse than saying the read failed.
    const expired = new Error("unauthorized");
    expired.status = 401;
    coreClientMock.listPrincipals.mockRejectedValue(expired);
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    await openTab("People");
    expect(await screen.findByText(/unauthorized/i)).toBeTruthy();
    expect(
      screen.queryByText(
        "Only workspace administrators can see who administers this workspace.",
      ),
    ).toBeNull();
    expect(
      screen.queryByText("Only workspace administrators can manage access."),
    ).toBeNull();
  });

  it("publishes the same number the badge shows, over both kinds", async () => {
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [
        PENDING,
        { ...PENDING, id: "henr_2", status: "approved" },
        // Expired: nobody's to decide, and core's summary drops it too.
        {
          ...PENDING,
          id: "henr_3",
          expires_at: new Date(Date.now() - 60_000).toISOString(),
        },
      ],
    });
    coreClientMock.listAccessRequests.mockResolvedValue({
      requests: [ACCESS_REQUEST],
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    // One request and one pending enrollment. The approved row is waiting on
    // its machine and the expired one on nobody, so neither is a decision.
    await waitFor(() => expect(get(pendingAccessCount).count).toBe(2));
    expect(get(pendingAccessCount).workspace).toBe("main");
    // The heading cannot disagree with the badge: one number, one rule.
    await waitFor(() =>
      expect(
        document
          .querySelector("[data-pending-access-count]")
          ?.textContent?.trim(),
      ).toBe("2"),
    );
    expect(document.querySelectorAll("[data-host-enrollment]")).toHaveLength(3);
  });

  it("does not claim a decision is needed for a ceremony its machine owns", async () => {
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [{ ...PENDING, status: "approved" }],
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    expect(await screen.findByText("Enrollment in progress")).toBeTruthy();
    expect(document.querySelector("[data-pending-access-count]")).toBeNull();
    await waitFor(() => expect(get(pendingAccessCount).count).toBe(0));
  });

  it("lets a person grant an agent's access request after confirming", async () => {
    coreClientMock.listAccessRequests.mockResolvedValue({
      requests: [ACCESS_REQUEST],
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    expect(await findWants()).toBeTruthy();
    expect(screen.getByText(/ship the release/)).toBeTruthy();

    // The section also holds an enrolling machine; act on the request row.
    const row = document.querySelector('[data-access-request="areq_1"]');
    await fireEvent.click(
      [...row.querySelectorAll("button")].find(
        (button) => button.textContent.trim() === "Approve…",
      ),
    );
    expect(coreClientMock.approveAccessRequest).not.toHaveBeenCalled();
    const confirm = row.querySelector("[data-access-request-confirm]");
    const copy = confirm.textContent.replace(/\s+/g, " ");
    expect(copy).toContain("approve and revoke machines");
    expect(copy).toContain(
      "Principal and human invitation revocation still require a person",
    );
    // No host in the roster for this principal, so none is named: the request
    // itself carries no host.
    expect(copy).not.toContain("shared key on");
    coreClientMock.listAccessRequests.mockResolvedValue({ requests: [] });
    await fireEvent.click(
      [...confirm.querySelectorAll("button")].find((button) =>
        button.textContent.trim().startsWith("Grant to"),
      ),
    );
    await waitFor(() =>
      expect(coreClientMock.approveAccessRequest).toHaveBeenCalledWith(
        "areq_1",
      ),
    );
    expect(coreClientMock.denyAccessRequest).not.toHaveBeenCalled();
    // Approving creates a grant, so Administrators must be re-read.
    await waitFor(() =>
      expect(coreClientMock.listPrincipals.mock.calls.length).toBeGreaterThan(
        1,
      ),
    );
  });

  it("denies an access request in one click and says nothing changed", async () => {
    coreClientMock.listAccessRequests.mockResolvedValue({
      requests: [ACCESS_REQUEST],
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    await findWants();
    const row = document.querySelector('[data-access-request="areq_1"]');
    coreClientMock.listAccessRequests.mockResolvedValue({ requests: [] });
    await fireEvent.click(
      [...row.querySelectorAll("button")].find(
        (button) => button.textContent.trim() === "Deny…",
      ),
    );
    const form = row.querySelector("[data-access-request-deny]");
    await fireEvent.input(form.querySelector("input"), {
      target: { value: "Use the release bot" },
    });
    await fireEvent.click(
      [...form.querySelectorAll("button")].find(
        (button) => button.textContent.trim() === "Deny request",
      ),
    );
    await waitFor(() =>
      expect(coreClientMock.denyAccessRequest).toHaveBeenCalledWith("areq_1", {
        reason: "Use the release bot",
      }),
    );
    expect(coreClientMock.approveAccessRequest).not.toHaveBeenCalled();
    expect(await screen.findByText(/Its access is unchanged/)).toBeTruthy();
  });

  it("tells an agent administrator that grant requests are people-only", async () => {
    // `/auth/access-requests` is human-only while the enrollment list allows
    // an auth-admin agent, so one reader can see one list and not the other.
    const refused = new Error("forbidden");
    refused.status = 403;
    authenticatedAgent.set({
      agent_id: "agent-fleet",
      actor_id: "actor-fleet",
      username: "fleet.host-a",
      principal_kind: "agent",
    });
    coreClientMock.listAccessRequests.mockRejectedValue(refused);
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    // The enrollment it may decide still shows.
    expect(await screen.findByText("J6FA-N4XI")).toBeTruthy();
    expect(
      await screen.findByText(
        "Agents asking for a grant are shown to people only.",
      ),
    ).toBeTruthy();
    // Not "ask for administration": it already has administration, and more
    // of it would still not let it read this.
    expect(
      screen.queryByText(
        "Only workspace administrators can see access requests.",
      ),
    ).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("never renders an empty section when a refused read hid the rows", async () => {
    const refused = new Error("forbidden");
    refused.status = 403;
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [],
    });
    coreClientMock.listAccessRequests.mockRejectedValue(refused);
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    await openTab("Pending");
    // Nothing to list, but the reader must not conclude nothing is waiting.
    expect(screen.queryByText("Nothing is waiting on you.")).toBeNull();
    expect(
      await screen.findByText(
        "Agents asking for a grant are shown to people only.",
      ),
    ).toBeTruthy();
  });

  it("does not let a read that started before a decision undo it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      coreClientMock.listAccessRequests.mockResolvedValue({
        requests: [ACCESS_REQUEST],
      });
      render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
      await findWants();
      const row = document.querySelector('[data-access-request="areq_1"]');

      // Put a poll in flight that still carries the undecided row, then
      // decide while it is out.
      let releaseStalePoll = () => {};
      coreClientMock.listAccessRequests.mockReturnValueOnce(
        new Promise((resolve) => {
          releaseStalePoll = () => resolve({ requests: [ACCESS_REQUEST] });
        }),
      );
      await vi.advanceTimersByTimeAsync(5_000);
      coreClientMock.listAccessRequests.mockResolvedValue({ requests: [] });

      await fireEvent.click(
        [...row.querySelectorAll("button")].find(
          (button) => button.textContent.trim() === "Deny…",
        ),
      );
      await fireEvent.click(
        [...row.querySelectorAll("button")].find(
          (button) => button.textContent.trim() === "Deny request",
        ),
      );
      await waitFor(() =>
        expect(coreClientMock.denyAccessRequest).toHaveBeenCalledWith(
          "areq_1",
          { reason: "" },
        ),
      );
      releaseStalePoll();
      // The decided row must not come back with its controls live.
      await waitFor(() =>
        expect(
          document.querySelector('[data-access-request="areq_1"]'),
        ).toBeNull(),
      );
    } finally {
      vi.useRealTimers();
    }
  });

  it("drops the previous reader's requests when the principal changes", async () => {
    // The reproduction from the review: a person is reading the page, the
    // session becomes an auth-admin agent without the page unmounting, and
    // the next request poll is refused. The person's request, its reason and
    // its approval controls must not survive that.
    coreClientMock.listAccessRequests.mockResolvedValue({
      requests: [ACCESS_REQUEST],
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    expect(await findWants()).toBeTruthy();
    expect(screen.getByText(/ship the release/)).toBeTruthy();
    await waitFor(() => expect(get(pendingAccessCount).count).toBe(2));

    const refused = new Error("forbidden");
    refused.status = 403;
    coreClientMock.listAccessRequests.mockRejectedValue(refused);
    authenticatedAgent.set({
      agent_id: "agent-fleet",
      actor_id: "actor-fleet",
      username: "fleet.host-a",
      principal_kind: "agent",
      auth_method: "host_assertion",
    });

    // No row, no reason, no controls — and the explanation stands alone.
    await waitFor(() =>
      expect(
        screen.getByText("Agents asking for a grant are shown to people only."),
      ).toBeTruthy(),
    );
    expect(document.querySelector("[data-access-request]")).toBeNull();
    expect(screen.queryByText(/ship the release/)).toBeNull();
    expect(document.querySelector("[data-access-request-wants]")).toBeNull();
    expect(screen.queryByRole("button", { name: "Approve…" })).toBeTruthy();
    // The enrollment this reader may still decide is the only Approve left.
    expect(screen.getAllByRole("button", { name: "Approve…" })).toHaveLength(1);
    // And the number stops counting what it may no longer see.
    await waitFor(() => expect(get(pendingAccessCount).count).toBe(1));
  });

  it("empties a section that a refused poll can no longer vouch for", async () => {
    // Same page, same reader: a read that starts succeeding and then is
    // refused must not leave its rows behind either.
    coreClientMock.listAccessRequests.mockResolvedValue({
      requests: [ACCESS_REQUEST],
    });
    coreClientMock.listPrincipals.mockResolvedValue({
      principals: [
        {
          agent_id: "p-someone",
          actor_id: "actor-someone",
          username: "someone@example.com",
          principal_kind: "human",
          created_at: "2026-03-01T10:00:00Z",
          revoked: false,
        },
      ],
      active_human_principal_count: 1,
    });
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    expect(await findWants()).toBeTruthy();
    // The people list shows this principal once.
    await openTab("People");
    await waitFor(() =>
      expect(screen.getAllByText("someone@example.com").length).toBe(1),
    );
    await openTab("Pending");

    const refused = new Error("forbidden");
    refused.status = 403;
    coreClientMock.listAccessRequests.mockRejectedValue(refused);
    coreClientMock.listPrincipals.mockRejectedValue(refused);
    // Deciding the enrollment re-reads every section, now against refusals.
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [],
    });
    const enrollment = document.querySelector("[data-host-enrollment]");
    await fireEvent.click(
      [...enrollment.querySelectorAll("button")].find(
        (button) => button.textContent.trim() === "Deny",
      ),
    );

    await waitFor(() =>
      expect(document.querySelector("[data-access-request]")).toBeNull(),
    );
    expect(screen.queryByText(/ship the release/)).toBeNull();
    // People is refused the same way, and must not keep its roster either.
    await openTab("People");
    await waitFor(() =>
      expect(screen.queryAllByText("someone@example.com")).toHaveLength(0),
    );
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("re-reads after a decision that reported failure", async () => {
    // Core grants and projects in separate steps, so a reported failure can
    // still have landed. The page must not take the error as the last word.
    coreClientMock.listAccessRequests.mockResolvedValue({
      requests: [ACCESS_REQUEST],
    });
    coreClientMock.approveAccessRequest.mockRejectedValue(
      new Error("the grant could not be recorded"),
    );
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    await findWants();
    const row = document.querySelector('[data-access-request="areq_1"]');
    await fireEvent.click(
      [...row.querySelectorAll("button")].find(
        (button) => button.textContent.trim() === "Approve…",
      ),
    );
    const adminReadsBefore = coreClientMock.listPrincipals.mock.calls.length;
    await fireEvent.click(
      [...row.querySelectorAll("button")].find((button) =>
        button.textContent.trim().startsWith("Grant to"),
      ),
    );
    expect(
      await screen.findByText(/the grant could not be recorded/),
    ).toBeTruthy();
    await waitFor(() =>
      expect(coreClientMock.listPrincipals.mock.calls.length).toBeGreaterThan(
        adminReadsBefore,
      ),
    );
  });

  it("says an access request read failed rather than showing nothing", async () => {
    coreClientMock.listPendingHostEnrollments.mockResolvedValue({
      enrollments: [],
    });
    coreClientMock.listAccessRequests.mockRejectedValue(
      new Error("core unreachable"),
    );
    render(AccessPage, { props: { data: { outOfWorkspaceMode: "local" } } });
    await openTab("Pending");
    expect(
      await screen.findByText(/Access requests did not load/),
    ).toBeTruthy();
  });
});
