# Per-request cost

PR-description mechanics, moved from the root [AGENTS.md](../../AGENTS.md); the root guide keeps the merge-blocking rule. Read this before opening a PR that adds or changes any read path, including streaming poll ticks.

For every new or changed read path, including streaming poll ticks, describe its complexity in the PR: what grows with the request/page, what grows with workspace size, the enforced bounds, and the indexes used before filtering and pagination. Run the scale gate described in `core/docs/performance.md` when changing SQL, authorization, projections, streams, startup, or migrations. Add a budget entry for new reads and justify any exact query-plan exception in the checked-in allowlist. Do not weaken a budget to make a regression pass.

Reviewers must treat hot-path O(workspace) work as a merge-blocking P1, including unbounded materialization, per-row queries, full ownership/graph rebuilds, and read-time text/JSON scans. New or changed hot paths cannot be deferred as a performance follow-up. Existing main hazards may use exact, finite checked-in baselines linked to their P1 repair, as documented in `core/docs/performance.md`; remove those entries when repaired.

## Ask policy

`GET /ask-policy` seeks the active version with `idx_ask_policy_active` and
pages `idx_ask_policy_proposed` with the caller's visibility filter. It returns
up to 50 proposals with up to eight stored event IDs each. A single scoped batch
seeks the event primary key for each distinct ID and checks visibility and trash
status. Collection and reattachment take O(page evidence refs) work. SQLite does
at most 400 indexed event lookups and applies the existing indexed access checks
to those candidates.
Each proposal stays on the page, and its quote appears only when all its refs
are visible. The shared scale fixture and `TestAskPolicyProposalPageBudget`
exercise 50 proposals with 400 distinct refs under a six-query HTTP budget,
including authentication and scoped read setup.

## Compact card inventory

`GET /cards?view=compact` uses the existing card primary-key seek and scoped
board, work metadata, and project lifecycle predicates before admitting up to
51 rows (50 plus cursor lookahead). The seek may pass rejected candidates when
visibility or lifecycle filters are selective. The access recheck batches the
returned IDs. Only the selected page's display fields are read and encoded,
including the stored prose. The compact view skips plan, movement, and
hierarchy enrichment.

`TestPerformanceCanonicalAdmission` checks a maximum-size compact page for both
readers on the 4,096-card fixture, including first, warm, and invalidated
requests. The budget is six statements and 30,000 VM steps. The fixture
measured six statements and 9,527 VM steps for the owner and six statements
and 21,116 VM steps for the partial reader in all three phases.
