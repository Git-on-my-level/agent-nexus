# Architectural decisions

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
Phase 2 flips the packing switch and installs migration 168, whose triggers
call the functions shipped in Phase 1. Explicit `on` then enables packed
writes and backfill. Phase 2 is forward-only relative to v0.13.86, including
in `read-only` mode. Phase 1 can decode packed values and rejects migration
168 on format-fenced workspaces. Returning to v0.13.86 requires a backup from
before that migration.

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
