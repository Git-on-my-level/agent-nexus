/**
 * An agent's request for a grant, wherever the reader meets it.
 *
 * The same request reaches a person twice: as a row on the Access page and as
 * a review item in the Inbox. Both hand over real authority, so both must say
 * the same thing before they do, and both must send the decisions core
 * accepts. Keeping the facts and the wording here is what stops one surface
 * from quietly becoming the easy way to skip the other's confirmation.
 */

import { GRANTS, grantInfo } from "$lib/authAdminModel.js";

function text(value) {
  return String(value ?? "").trim();
}

/** The grants a request names, canonical and in display order. */
export function requestedGrants(request) {
  const names = Array.isArray(request?.grants)
    ? request.grants
    : [request?.grant].filter(Boolean);
  const canonical = new Set(
    names.map((name) =>
      text(name) === "auth-admin" ? "access.admin" : text(name),
    ),
  );
  const known = GRANTS.map((grant) => grant.id).filter((id) =>
    canonical.has(id),
  );
  const unknown = [...canonical].filter(
    (id) => id && !GRANTS.some((grant) => grant.id === id),
  );
  return [...known, ...unknown];
}

/**
 * The access facts carried by an inbox item, or null when it is an ordinary
 * review. Core enriches access-backed items with `access_request_id`; nothing
 * else distinguishes them, and guessing from the id or the title would make
 * an ordinary review inherit grant controls.
 *
 * @param {object} item raw inbox item
 */
export function accessRequestFromInboxItem(item) {
  const requestId = text(item?.access_request_id);
  if (!requestId) return null;
  const grants = requestedGrants({
    grants: item?.requested_grants,
    grant: item?.requested_grant,
  });
  return {
    requestId,
    grant: grants[0] ?? "",
    grants,
    requesterPrincipalId: text(item?.requester_principal_id),
    requesterLabel: text(item?.requester_label),
  };
}

/** "Triage and revise asks and Answer asks under a ruling". */
export function grantPhrase(grants = []) {
  const labels = grants.map((grant) => grantInfo(grant).label);
  if (labels.length < 2) return labels[0] ?? "this permission";
  return `${labels.slice(0, -1).join(", ")} and ${labels.at(-1)}`;
}

/**
 * What approving actually hands over, in one paragraph.
 *
 * `hostSlug` is included only when the caller knows one: an inbox item
 * carries no host, and naming a host that may not exist would make the
 * warning less true, not more complete.
 *
 * @param {{ who?: string, grant?: string, grants?: string[], hostSlug?: string }} input
 */
export function describeGrantAuthority({
  who = "This agent",
  grant = "",
  grants = undefined,
  hostSlug = "",
} = {}) {
  const subject = text(who) || "This agent";
  const list = requestedGrants({ grants, grant });
  const host = text(hostSlug);
  return [
    `${subject} will be able to ${list.map((id) => grantInfo(id).power).join("; ") || "use this permission"}.`,
    list.includes("access.admin")
      ? "Principal and human invitation revocation still require a person."
      : "",
    host
      ? `Granting this agent trusts every process that can read the shared key on ${host} and request this agent name.`
      : "",
    "This grant is audited.",
  ]
    .filter(Boolean)
    .join(" ");
}

/**
 * The question above the confirmation.
 *
 * @param {{ who?: string, grant?: string, grants?: string[] }} input
 */
export function grantConfirmTitle({
  who = "This agent",
  grant = "",
  grants = undefined,
} = {}) {
  const subject = text(who) || "This agent";
  return `Give ${subject} ${grantPhrase(requestedGrants({ grants, grant }))}?`;
}
