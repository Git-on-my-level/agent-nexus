export const grantLabels = {
  "access.admin": "Manage agent access",
  "asks.triage": "Triage and revise asks",
  "asks.answer_under_ruling": "Answer asks under a ruling",
};

export function principalGrants(principal) {
  return principal.grants ?? (principal.auth_admin ? ["access.admin"] : []);
}
