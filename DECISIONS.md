# Architectural decisions

## 2026-12-01 — Marked compression for workspace storage

Store eligible authorization atom bodies, artifact reference manifests and
local blobs as marked zstd. The historical formats remain readable, and
content addresses continue to hash original bytes. Authorization triggers
read decoded values and skip reindexing a representation-only rewrite.
SQLite backfill progress commits with each bounded primary-key batch.
Local blob replacement uses the SQLite writer lock shared with collection.
The first release installs the decoders with `read-only` as its default.
Packed writes and backfill require explicit `on` until decoder-capable
restore tooling is deployed and verified.
This release is forward-only once it has opened a workspace. Migration 164
rewrites triggers to call functions registered by decoder-capable core builds,
even when writes stay raw. Recover by restoring a verified pre-upgrade backup
or running a decoder-capable core. Never rerun the previous image against an
upgraded workspace.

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
