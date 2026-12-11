# Workspace storage compression

## Rollout and rollback

**Phase 1** ships the SQL functions and Go readers for both storage formats.
It uses the v0.13.86 schema through migration 163 and writes raw values in
every mode. Core treats `ANX_STORAGE_COMPRESSION=on` as `read-only` and logs
that packing is disabled. The online backfill is paused. The offline
`anx-storage-compress` command refuses packing and accepts `--status`.

Phase 1 can roll back directly to v0.13.86 for workspaces that have only used
those releases. New databases start in SQLite incremental auto-vacuum mode.
Existing databases retain their mode, and the watchdog reclaims a bounded
batch of pages on databases already in incremental mode. v0.13.86 can open
and write to a database in either mode after Phase 1 has run.

**Phase 2** flips the build-time `StorageCompressionPhase2` switch. It applies
migration 174 in every compression mode and enables packing and backfill
with `ANX_STORAGE_COMPRESSION=on`. The default remains `read-only`.
Phase 2 is forward-only relative to v0.13.86 as soon as migration 174 runs.
A rollback to Phase 1 can serve the migrated workspace and read packed
values. The migration and packed data stay in place, so returning from there
to v0.13.86 requires restoring a verified backup from before migration 174.

## Formats and readers

- `resource_access_atom_bodies.body` uses a BLOB containing `ANXZ1\x00` and
  a zstd frame for packed values. The existing table uses raw BLOBs and
  can also read legacy TEXT. For a marked BLOB, the atom digest distinguishes
  a legacy marker collision from a packed value. Matching and integrity
  checks continue to hash the original bytes with SQLite NOCASE semantics.
- `artifacts.content_refs_json` is the only manifest column. Raw manifests
  remain TEXT, missing manifests remain NULL, and packed values use the
  same marker as atom bodies. The decoder checks the SQLite storage class
  and marker. Raw manifests are JSON TEXT, while a raw atom BLOB can start
  with the marker and needs digest disambiguation. Values smaller than 256
  bytes stay raw, except atom marker collisions. The codec otherwise requires at least a 10% reduction, including
  the marker. Values above the row decoder's 64 MiB bound remain raw.
- The local filesystem and sharded object-store backends store packed files
  as `ANXBLOBZ1\n` followed by a zstd frame with a content size. Normal files
  below 512 bytes or saving under 10% stay raw. SHA-256 still names the
  original payload. A full read verifies decoded bytes against that address
  and tries the raw bytes if frame decoding or verification fails. Streams
  can switch to verified raw bytes if decoding fails before the first byte.
  Use a full read to disambiguate a legacy raw payload that itself contains a
  valid frame after the marker. `Stat` uses the frame header's content size
  when present. Directory usage reports bytes on disk.

Migration 164 updates existing SQLite triggers and views and verifies that
readers use the decoders. The atom decoder
serves mention insertion, late identity matches, sentinel promotion,
receipt-stream prose checks, fallback access graph reads and atom digest
verification. Artifact ownership extraction, document history and card
manifest pruning use decoded representations. Incomplete-manifest indexes
and admission predicates depend only on NULL. Search projects canonical
text or loads artifact content through the blob backend. Core has no direct
file-serving route for this store. S3 uses its existing raw transport and
object format.

The row worker selects by the atom digest or artifact primary key, plans
compression outside the writer lock, and verifies original bytes after
writing. The cursor, high-water key and counters commit together. The
worker uses a zero busy timeout and yields between chunks. A busy
checkpoint, the watchdog's last pinned result, or a WAL over the configured
warning threshold defers work. The worker samples checkpoints every two seconds
at most. Chunks visit up to
200 rows and target 4 MiB or 50 ms of write work. An individual oversized
row is processed on its own. Artifact edge and document-history rebuilds
are suppressed for equal decoded manifests. Small epoch triggers can still
advance as part of the write.

Local enumeration uses bounded directory reads and counts source bytes and
decoded validation bytes toward each tick's budget. An unfinished
scan can revisit file names after a restart. A marker-only probe skips packed
files and ambiguous legacy files that start with the marker. The worker
verifies both the source address and the decoded replacement before
publication. It fsyncs a temporary file, takes the SQLite writer lock
also used by GC, checks that the original inode is still present, and
renames the file over it. A hardlinked backup keeps the old inode.

## Phase 2 operations

Verify a pre-upgrade backup and decoder-capable restore tooling before
enabling Phase 2. Backups taken after migration 174 require a decoder-capable
core.
The OSS backup and restore scripts copy the SQLite and file bytes and
verify physical bundle checksums. Both `anx-sqlite-compact` and
`anx-access-reclaim` copy stored SQLite values and verify the result.
Any external tool that verifies a content address must hash bytes produced
by the local blob decoder.

A serving core refuses to apply migration 174 to an established workspace
until a verified pre-phase2 recovery point is pinned. With core stopped, put
the backup bundle at `<deployment_root>/recovery/pre-phase2` and run
`anx-core storage-maintenance pin-recovery` (`--restored` accepts a bundle
recorded for another directory when its content digest matches);
`pin-status --json` reports the gate. When the bundle holds
`workspace/state.sqlite.zst` and the stopped workspace has no WAL or journal
bytes, verification streams the decoded payload against the live
`state.sqlite` and checks the live file directly, writing nothing to scratch
space. A payload that differs from the live bytes, such as an online backup,
is decoded into `ANX_BACKUP_VERIFY_TMPDIR`, which needs the decoded size
plus 8 GiB free.

Build and run the offline command with core stopped. It acquires the
serving lease and SQLite's exclusive lock. The workspace must already
have completed migration 173. The command installs and records the verified
migration 174 before backfill. Use `--blob-root` for a custom local store.

```sh
cd core
go build -o ./anx-storage-compress ./cmd/anx-storage-compress
ANX_STORAGE_COMPRESSION=on ./anx-storage-compress --workspace "$ANX_WORKSPACE_ROOT" --vacuum
./anx-storage-compress --workspace "$ANX_WORKSPACE_ROOT" --status
```

The offline command reports stored payload bytes, allocated SQLite
`dbstat` bytes, local file bytes and total database size. `--vacuum` drains
all free pages only when the database is already in incremental mode.
A representation rewrite preserves logical payload bytes. `off` and
`read-only` make offline execution a no-op, including the vacuum option.

Re-enabling `on` resumes unfinished classes. A class marked complete stays
complete across restarts and mode changes, including when using the offline
command. Blob progress is tied to the configured absolute root. Changing that
root starts a new blob pass. Raw values written after a pass finished remain
raw.

`--status` reports `storage compression not installed` before migration 174.
Afterward, it reads the small progress table and checks a bounded primary-key
window for remaining rows. A capped value is a lower bound. While online,
look for `storage compression` log entries with class, rows visited,
rewrites and before/after bytes. Mismatched local blob addresses are skipped
and logged for operator review. A row the backfill cannot verify is left
intact, with its class and key logged, and the cursor advances. Reads and
authorization triggers still fail on corrupt packed data.
