import { refreshAgentRoster } from "$lib/agentRoster.js";
import { accessErrorMessage as message } from "$lib/accessErrors.js";
import { listPrincipalsBounded } from "$lib/authPrincipals.js";
import { coreClient } from "$lib/coreClient";
import { isAdministrationRefusal } from "$lib/coreAuthErrors.js";
import { createDecisionEpoch } from "$lib/decisionEpoch.js";

const SECTION_KEYS = [
  "hosts",
  "pending",
  "requests",
  "tokens",
  "principals",
  "invites",
  "audit",
];

const idle = () => ({ status: "idle", error: "", forbidden: false });

function sameIds(next, current) {
  return (
    next.length === current.length &&
    next.every((entry, index) => entry.id === current[index]?.id)
  );
}

function without(map, id) {
  return Object.fromEntries(Object.entries(map).filter(([key]) => key !== id));
}

/**
 * What the Access page read, and the writes that change it.
 *
 * Every list here is inventory one principal was allowed to see, so every
 * read goes through `readForThisReader`, every decision through the
 * decision epoch, and `forget` drops it all when the reader changes. The
 * page keeps what depends on the session and the route (which lists this
 * reader may see, the shell badge, names from the registries) and hands it
 * in as callbacks.
 */
export class AccessPageData {
  /** Section state: each section loads and fails on its own. */
  sections = $state(
    Object.fromEntries(SECTION_KEYS.map((key) => [key, idle()])),
  );
  loaded = $state(false);
  hosts = $state([]);
  pending = $state([]);
  accessRequests = $state([]);
  tokens = $state([]);
  principals = $state([]);
  /** False when the bounded walk over principal pages stopped early. */
  principalsComplete = $state(true);
  activeHumanPrincipalCount = $state(0);
  invites = $state([]);
  auditEvents = $state([]);
  auditCursor = $state("");
  /**
   * The first host to arrive while this page was watching an empty workspace.
   *
   * Held separately from the live hosts so the confirmation says which
   * machine answered, and so it keeps saying it after a later read returns
   * several.
   */
  arrivedHost = $state(null);
  /**
   * Hosts were read at least once and there were none.
   *
   * Decides whether the next roster read is the first machine arriving, not
   * whether to poll: the setup panel watches its own token for redemption,
   * which is one indexed row, and the roster is read once when that says a
   * machine used it.
   */
  watchingForFirstHost = false;
  notice = $state("");
  /** Busy action per enrollment id, so one decision cannot re-enable another. */
  enrollmentBusy = $state({});
  enrollmentErrors = $state({});
  /** Busy action per request id: two decisions can be in flight at once. */
  requestBusy = $state({});
  requestErrors = $state({});

  // Reads that overlap a decision carry pre-decision rows; see decisionEpoch.
  decisions = createDecisionEpoch();

  /**
   * @param {{
   *   publish: (forbidden?: boolean) => void,
   *   canDecide: () => boolean,
   *   requestName: (request: any) => string,
   * }} options
   */
  constructor({ publish, canDecide, requestName }) {
    this.publish = publish;
    this.canDecide = canDecide;
    this.requestName = requestName;
  }

  settle(key, result, apply) {
    if (result.status === "fulfilled") {
      apply(result.value);
      this.sections[key] = { status: "ready", error: "", forbidden: false };
    } else if (isAdministrationRefusal(result.reason)) {
      // Refused means this reader may not see it. Every `apply` reads its
      // list out of the response, so handing it nothing empties the section
      // rather than leaving the previous reader's rows on screen.
      apply(undefined);
      this.sections[key] = { status: "ready", error: "", forbidden: true };
    } else {
      this.sections[key] = {
        status: "error",
        error: message(result.reason, "This did not load."),
        forbidden: false,
      };
    }
  }

  /**
   * Await reads for the reader who started them.
   *
   * Returns null once the reader has changed, so the caller applies nothing.
   * A response that arrives after the session became someone else would
   * repaint their rows and, worse, clear the refusal that hid them. Going
   * through here is what keeps that from depending on each caller
   * remembering.
   */
  async readForThisReader(reads) {
    const epoch = this.decisions.current();
    const results = await Promise.allSettled(reads);
    return this.decisions.isStale(epoch) ? null : results;
  }

  // Hosts and tokens only. The two lists above them have their own reader,
  // which polls; loading them here as well fetched each of them twice on
  // every roster event.
  loadHosts = async () => {
    const results = await this.readForThisReader([
      coreClient.listHosts(),
      coreClient.listHostEnrollmentTokens(),
    ]);
    if (!results) return;
    const [hostsResult, tokensResult] = results;
    this.settle("hosts", hostsResult, (value) => {
      const next = value?.hosts ?? [];
      /*
       * A machine that enrolls with a token never files a request, so nothing
       * else on this page would notice it. Watch the roster while there are
       * none and name the first one that answers, so the reader sees the setup
       * they just started finish without reloading.
       */
      const live = next.filter((host) => !host.revoked_at);
      if (this.watchingForFirstHost && !this.arrivedHost && live.length) {
        this.arrivedHost = live[0];
      }
      // A confirmation outlives its machine otherwise: revoke the host it
      // names and the green card keeps saying the workspace has it.
      if (
        this.arrivedHost &&
        !live.some((host) => host.id === this.arrivedHost.id)
      ) {
        this.arrivedHost = null;
      }
      this.watchingForFirstHost = live.length === 0;
      this.hosts = next;
    });
    this.settle("tokens", tokensResult, (value) => {
      this.tokens = value?.enrollment_tokens ?? [];
    });
  };

  /**
   * People, invites and the audit log. Principals are read page by page
   * (bounded) rather than one newest-first page: humans and standalone
   * agents past the first 200 principals used to vanish, and an agent's
   * grants fall back to this list where the roster does not carry them.
   */
  loadPeople = async () => {
    const results = await this.readForThisReader([
      listPrincipalsBounded(coreClient, { limit: 200 }),
      coreClient.listInvites(),
      coreClient.listAuthAudit({ limit: 50 }),
    ]);
    if (!results) return;
    const [principalsResult, invitesResult, auditResult] = results;
    this.settle("principals", principalsResult, (value) => {
      this.principals = value?.principals ?? [];
      this.principalsComplete = value ? value.complete : true;
      this.activeHumanPrincipalCount = value?.activeHumanCount ?? 0;
    });
    this.settle("invites", invitesResult, (value) => {
      this.invites = value?.invites ?? [];
    });
    this.settle("audit", auditResult, (value) => {
      this.auditEvents = value?.events ?? [];
      this.auditCursor = value?.next_cursor ?? "";
    });
  };

  /**
   * Both lists in the "Waiting for you" section, from one reader.
   *
   * An enrolling machine polls every few seconds, so this does too; an agent
   * can ask for a grant at any moment, so that list refreshes on the same
   * tick. A read that fails keeps the rows it already has and says the read
   * failed, rather than reporting an empty section it cannot vouch for.
   */
  loadPending = async () => {
    const results = await this.readForThisReader([
      coreClient.listPendingHostEnrollments(),
      coreClient.listAccessRequests(),
    ]);
    if (!results) return;
    const [pendingResult, requestsResult] = results;
    let changed = false;
    this.settle("pending", pendingResult, (value) => {
      const next = value?.enrollments ?? [];
      changed = !sameIds(next, this.pending);
      this.pending = next;
    });
    this.settle("requests", requestsResult, (value) => {
      this.accessRequests = value?.requests ?? [];
    });
    this.publish(
      [this.sections.pending, this.sections.requests].every(
        (section) => section.forbidden,
      ),
    );
    if (changed) {
      void this.loadHosts();
      void refreshAgentRoster();
    }
  };

  loadAll = async () => {
    await Promise.all([
      this.loadHosts(),
      this.loadPending(),
      this.loadPeople(),
    ]);
    this.loaded = true;
  };

  /**
   * Drop everything this page read for whoever was signed in a moment ago.
   *
   * When the session becomes someone else without the page unmounting, none
   * of it is vouched for any more: in-flight reads are discarded, the rows
   * go, and each section returns to idle.
   */
  forget() {
    this.decisions.invalidate();
    this.hosts = [];
    this.arrivedHost = null;
    this.watchingForFirstHost = false;
    this.pending = [];
    this.accessRequests = [];
    this.tokens = [];
    this.principals = [];
    this.principalsComplete = true;
    this.activeHumanPrincipalCount = 0;
    this.invites = [];
    this.auditEvents = [];
    this.auditCursor = "";
    this.notice = "";
    this.enrollmentErrors = {};
    this.requestErrors = {};
    for (const key of SECTION_KEYS) this.sections[key] = idle();
    this.loaded = false;
  }

  decideAccessRequest = async (request, action, reason = "") => {
    // The rows are gated already; this is the second lock on the authority.
    if (!this.canDecide()) return;
    this.requestBusy = { ...this.requestBusy, [request.id]: action };
    this.requestErrors = { ...this.requestErrors, [request.id]: "" };
    await this.decisions.during(async () => {
      try {
        if (action === "approve") {
          await coreClient.approveAccessRequest(request.id);
        } else {
          await coreClient.denyAccessRequest(request.id, { reason });
        }
        this.accessRequests = this.accessRequests.filter(
          (entry) => entry.id !== request.id,
        );
        this.publish();
        this.notice =
          action === "approve"
            ? `${this.requestName(request)} now has the permissions it asked for.`
            : `Denied ${this.requestName(request)}. Its access is unchanged.`;
      } catch (error) {
        this.requestErrors = {
          ...this.requestErrors,
          [request.id]: message(
            error,
            action === "approve"
              ? "The request was not approved."
              : "The request was not denied.",
          ),
        };
      } finally {
        this.requestBusy = without(this.requestBusy, request.id);
      }
    });
    // Re-read either way, after the epoch has settled so this read is kept.
    // A decision that reported failure may still have landed (core grants and
    // projects in separate steps), and a reader must not be told the grant
    // failed while the agent holds it. The roster carries the grants the
    // directory shows, so it is re-read too.
    await Promise.all([
      this.loadPeople(),
      this.loadPending(),
      this.loadHosts(),
    ]);
  };

  decideEnrollment = async (enrollment, action) => {
    this.enrollmentBusy = { ...this.enrollmentBusy, [enrollment.id]: action };
    this.enrollmentErrors = { ...this.enrollmentErrors, [enrollment.id]: "" };
    await this.decisions.during(async () => {
      try {
        if (action === "approve") {
          await coreClient.approveHostEnrollment(enrollment.id);
        } else {
          await coreClient.denyHostEnrollment(enrollment.id);
        }
        this.pending = this.pending.filter(
          (entry) => entry.id !== enrollment.id,
        );
        this.publish();
        this.notice =
          action === "approve"
            ? `Approved ${enrollment.requested_slug}. It appears under Hosts once the machine finishes enrolling.`
            : `Denied ${enrollment.requested_slug}.`;
      } catch (error) {
        this.enrollmentErrors = {
          ...this.enrollmentErrors,
          [enrollment.id]: message(
            error,
            action === "approve"
              ? "The request was not approved."
              : "The request was not denied.",
          ),
        };
      } finally {
        this.enrollmentBusy = without(this.enrollmentBusy, enrollment.id);
      }
    });
    // Re-read either way, after the epoch has settled so this read is kept: a
    // decision that reported failure may still have landed.
    await Promise.all([
      this.loadHosts(),
      this.loadPeople(),
      this.loadPending(),
    ]);
  };

  saveExclusions = (host, names) =>
    this.#applyHostPatch(host, { excluded_names: names });

  // An empty name restores the slug; core trims and bounds it.
  renameHost = async (host, displayName) => {
    await this.#applyHostPatch(host, { display_name: displayName });
    const label = displayName.trim() || host.slug;
    this.notice = `${host.slug} now shows as ${label}.`;
  };

  #applyHostPatch = async (host, patch) => {
    const epoch = this.decisions.current();
    const result = await coreClient.patchHost(host.id, patch);
    if (this.decisions.isStale(epoch)) return;
    const updated = result?.host;
    if (updated) {
      this.hosts = this.hosts.map((entry) =>
        entry.id === updated.id ? updated : entry,
      );
    }
    void refreshAgentRoster();
  };

  // Human-only; core refuses agents. The reply carries the updated host.
  async applyPersonaChange(request) {
    const updated = (await request)?.host;
    if (updated) {
      this.hosts = this.hosts.map((h) => (h.id === updated.id ? updated : h));
    }
    void refreshAgentRoster();
  }

  archiveAgent = async (entry) => {
    await this.applyPersonaChange(
      coreClient.archiveHostAgent(entry.hostId, entry.name),
    );
    this.notice = `Archived ${entry.name} on ${entry.hostSlug}. It can’t act until you restore it.`;
  };

  restoreAgent = async (entry) => {
    await this.applyPersonaChange(
      coreClient.restoreHostAgent(entry.hostId, entry.name),
    );
  };

  revokeHostAccess = async (host) => {
    await coreClient.revokeHost(host.id);
    await Promise.all([
      this.loadHosts(),
      this.loadPeople(),
      refreshAgentRoster(),
    ]);
  };

  createToken = async (payload) => {
    const result = await coreClient.createHostEnrollmentToken(payload);
    await this.loadHosts();
    return result;
  };

  revokeToken = async (token) => {
    await coreClient.revokeHostEnrollmentToken(token.id);
    await this.loadHosts();
  };

  // A one-time token belongs to the person who asked for it; showing it to
  // whoever is signed in by the time it arrives would hand it over.
  createHumanInvite = async () => {
    const epoch = this.decisions.current();
    const result = await coreClient.createInvite({ kind: "human" });
    if (this.decisions.isStale(epoch)) return "";
    void this.loadPeople();
    return result?.token ?? "";
  };

  withdrawInvite = async (inviteId) => {
    await coreClient.revokeInvite(inviteId);
    await this.loadPeople();
  };

  revokePrincipalAccess = async (agentId, body) => {
    await coreClient.revokePrincipal(agentId, body);
    await this.loadPeople();
  };

  loadMoreAudit = async () => {
    if (!this.auditCursor) return;
    const epoch = this.decisions.current();
    const result = await coreClient.listAuthAudit({
      limit: 50,
      cursor: this.auditCursor,
    });
    if (this.decisions.isStale(epoch)) return;
    this.auditEvents = [...this.auditEvents, ...(result?.events ?? [])];
    this.auditCursor = result?.next_cursor ?? "";
  };
}
