/**
 * The permissions a person can give an agent, in the words the Access page,
 * the grant panel and agent requests all use. `power` completes "will be able
 * to …"; `risk` drives the warning tone.
 */
const PASSES_ON =
  "give other agents permissions, including Manage agent access";

export const GRANTS = Object.freeze([
  {
    id: "asks.triage",
    label: "Triage and revise asks",
    short: "Triage asks",
    description:
      "Merge duplicate asks, fix their wording and route them before a person reads them.",
    power:
      "merge, reword and route other agents' asks before a person reads them",
    risk: "moderate",
  },
  {
    id: "asks.answer_under_ruling",
    label: "Answer asks under a ruling",
    short: "Answer under ruling",
    description:
      "Answer an ask on a person's behalf when a standing ruling already decides it.",
    power:
      "answer asks for a person wherever a standing ruling already decides them",
    risk: "moderate",
  },
  {
    id: "access.admin",
    label: "Manage agent access",
    short: "Manage access",
    description: `Approve machines, issue enrollment tokens, revoke hosts, read every private board and the access log, and ${PASSES_ON}.`,
    power: `approve and revoke machines, issue enrollment tokens, read every private board and the access log, and ${PASSES_ON}`,
    risk: "high",
  },
]);

const BY_ID = new Map(GRANTS.map((grant) => [grant.id, grant]));

/** Facts for one grant id; unknown ids stay visible under their own name. */
export function grantInfo(id) {
  return (
    BY_ID.get(id) ?? {
      id,
      label: String(id ?? ""),
      short: String(id ?? ""),
      description: "",
      power: `use the ${id} permission`,
      risk: "moderate",
    }
  );
}

export const grantLabels = Object.fromEntries(
  GRANTS.map((grant) => [grant.id, grant.label]),
);

export function principalGrants(principal) {
  return principal.grants ?? (principal.auth_admin ? ["access.admin"] : []);
}

/** Adapter names: every session of that tool on a machine shares the name. */
export const ADAPTER_NAMES = new Set([
  "claude",
  "codex",
  "cursor",
  "omp",
  "generic",
]);
