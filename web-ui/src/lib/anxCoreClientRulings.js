/**
 * Client rows for standing rulings, sending an ask back and the workspace
 * ask policy. They live beside `anxCoreClient.js` (which is at its size
 * limit) and are spread into its command table, so they get the same actor,
 * routing and error handling as every other method.
 */
export const rulingCommands = (q, b, pb, pathParams) => [
  [
    "createStandingRuling",
    "rulings.create",
    (payload) => ({ options: b(payload) }),
  ],
  [
    "listStandingRulings",
    "rulings.list",
    (filters) => ({ options: q(filters) }),
  ],
  ["getAskPolicy", "asks.policy.show"],
  [
    "listAskPolicyVersions",
    "asks.policy.history",
    (filters) => ({ options: q(filters) }),
  ],
  ["putAskPolicy", "asks.policy.edit", (payload) => ({ options: b(payload) })],
  [
    "confirmAskPolicy",
    "asks.policy.confirm",
    (version, payload) => pb(pathParams({ version }), payload),
  ],
  [
    "rejectAskPolicy",
    "asks.policy.reject",
    (version, payload) => pb(pathParams({ version }), payload),
  ],
  [
    "setPrincipalGrants",
    "auth.grants.set",
    (id, payload) => pb(pathParams({ principal_id: id }), payload),
  ],
  [
    "asksRetire",
    "asks.retire",
    (askRef, payload) => pb(pathParams({ ask_id: askRef }), payload),
  ],
];
