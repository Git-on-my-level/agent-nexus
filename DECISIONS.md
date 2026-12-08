# Architectural decisions

## 2026-12-05 — Decide inbox signal quality

Ask quality lint is on unless a workspace sets `lint.quality` to `warn` or
`off`. An omitted `quality` means enforce. `lint.mode` stays `off` by default,
so older rules (duplicates, pointer-only, already ruled) do not start
rejecting asks. The new checks are deterministic: a pointer at missing
review links, a recommendation that only tells the reader to decide, a vague
plural without item identifiers, and empty `checked_sources` when
`ask.provenance` is `require`. `ANX_ASK_LINT` still caps the level.
`ANX_ASK_REVIEW_LINKS`, when set, still wins over the quality raise for
review links. When it is unset, a review ask with no link is rejected.

An optional semantic hook (`lint.hook`) is off unless a workspace sets an
https URL and a mode. It is an external service. Transport failure warns and
does not block. No model runs inside Agent Nexus.

`routing.ops_agent` receives ops-hygiene asks, including loop-health alerts,
before a human. Human-reserved actions (irreversible, cost, access, spend,
customer messages, product changes) and an escalation that names what was
tried still reach Decide. Confirming a ruling supersedes other proposals in
the same scope and topic, except ones related as independent or amends. The
workspace ops agent may withdraw another agent's proposal only with
`--superseded-by` and a reason. A newer human decision or linked ruling flags
an ask `possibly_moot`. The flag is evidence. It does not close the ask.

Published policies that omit `quality` start enforcing the new checks and
review links. Set `lint.quality` to `warn` to keep them non-blocking.
Migration 169 indexes existing notes that carry `decided_by` once, then
keeps the index current with a trigger.

## 2026-12-05 — Durable inbox handles

Inbox items expose a stored, workspace-local `inbox:<handle>`. The allocator uses the
legacy identity to select a lowercase, grouped token without confusable digits.
A unique index reserves the spelling even when a projection is removed or rebuilt.
Legacy IDs remain accepted and continue to key response claims, retries and drafts.
Handle lookup leads to the original record's authorization and lifecycle checks.
Migration 171 backfills in bounded transactions and leaves source rows intact.
Existing resource handles and dated ruling IDs keep their current spelling.

## 2026-12-01 — Marked compression for workspace storage

Store eligible authorization atom bodies, artifact reference manifests and
local blobs as marked zstd. The historical formats remain readable, and
content addresses continue to hash original bytes. Authorization triggers
read decoded values and skip reindexing a representation-only rewrite.
SQLite backfill progress commits with each bounded primary-key batch.
Local blob replacement uses the SQLite writer lock shared with collection.
Phase 1 ships the SQL functions and Go readers, caps the migration ledger at
163, and writes raw values even when configured with `on`. Phase 1 can roll
back directly to v0.13.86 for workspaces that have only used those releases.
Phase 2 flips the packing switch and installs migration 164, whose triggers
call the functions shipped in Phase 1. Explicit `on` then enables packed
writes and backfill. Phase 2 is forward-only relative to v0.13.86, including
in `read-only` mode. Phase 1 can serve a workspace after migration 164. A
return to v0.13.86 then requires a backup from before that migration.

New workspace databases start in incremental auto-vacuum mode. The WAL
watchdog drains a bounded page budget and defers reclaim when snapshots
pin the WAL. Existing databases retain their configured mode.

## 2026-11-27 — Operating rulings in Decide (end-state §2.4)

Extend the workspace-local standing-ruling primitive with operating rulings.
A pending ruling row is the canonical source of its Decide item. Human
confirmation records the ruling and the supersession transitions atomically
with its replay receipt. This extends the existing decision loop with a
dedicated confirmation action and preserves ask-backed standing answers.

The CLI projects account-scope rulings from authorized workspace enrollments.
Each workspace owns its records. Fleet readers check for ID and alias
collisions across the combined projection. The local snapshot supports
offline lookup and maintenance checks, while core remains authoritative for
automatic ask answers.
