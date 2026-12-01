# Workspace storage compression

This release defaults to `ANX_STORAGE_COMPRESSION=read-only`. It installs
the decoders and migration 164, writes raw values, and leaves backfill paused.
`off` has the same behavior. Explicitly setting `on` enables packed writes and
the background pass. A later release can change the default after
decoder-capable restore tooling has been deployed and verified.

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

## Operations

**This release is forward-only once it has opened a workspace.** Migration
164 rewrites triggers to call functions this release registers, even with
`read-only` or `off`. For rollback, restore a verified pre-upgrade backup or
run a decoder-capable core. Never rerun the previous image against an upgraded
workspace. Backups taken after migration 164 also require a decoder-capable
core.
The OSS backup and restore scripts copy the SQLite and file bytes and
verify physical bundle checksums. Both `anx-sqlite-compact` and
`anx-access-reclaim` copy stored SQLite values and verify the result.
Any external tool that verifies a content address must hash bytes produced
by the local blob decoder.

Build and run the offline command with core stopped. It acquires the
serving lease and SQLite's exclusive lock. The workspace must already
have completed migration 163. The command installs and records the verified
migration 164 before backfill. Use `--blob-root` for a custom local store.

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

`--status` reports `storage compression not installed` before migration 164.
Afterward, it reads the small progress table and checks a bounded primary-key
window for remaining rows. A capped value is a lower bound. While online,
look for `storage compression` log entries with class, rows visited,
rewrites and before/after bytes. Mismatched local blob addresses are skipped
and logged for operator review. A row the backfill cannot verify is left
intact, with its class and key logged, and the cursor advances. Reads and
authorization triggers still fail on corrupt packed data.
