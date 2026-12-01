# Workspace storage compression

`ANX_STORAGE_COMPRESSION=on` enables new packed writes and a background
pass. Both `off` and `read-only` read all existing formats and write raw
values. A new local file whose payload begins with the blob marker is
wrapped in all modes to distinguish it from a stored frame. Re-enable
`on` to resume an incomplete SQLite pass. Changes made while a finished
pass is paused remain readable in their original format.

## Formats and readers

- `resource_access_atom_bodies.body` uses a BLOB containing `ANXZ1\x00` and
  a zstd frame for packed values. The existing table uses raw BLOBs and
  can also read legacy TEXT. For a marked BLOB, the atom digest distinguishes
  a legacy marker collision from a packed value. Matching and integrity
  checks continue to hash the original bytes with SQLite NOCASE semantics.
- `artifacts.content_refs_json` is the only manifest column. Raw manifests
  remain TEXT, missing manifests remain NULL, and packed values use the
  same marker as atom bodies. The decoder checks both the SQLite storage
  class and marker. Values smaller than 256 bytes stay raw, except marker
  collisions. The codec otherwise requires at least a 10% reduction, including
  the marker. Values above the row decoder's 64 MiB bound remain raw.
- The local filesystem and sharded object-store backends store packed files
  as `ANXBLOBZ1\n` followed by a zstd frame with a content size. Normal files
  below 512 bytes or saving under 10% stay raw. SHA-256 still names the
  original payload. The reader checks the original address for ambiguous
  legacy files containing the marker. Blob `Stat` and stream lengths report
  logical bytes, and directory usage reports bytes on disk.

Migration 164 updates the existing SQLite trigger programs. The decoder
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
worker uses a zero busy timeout and yields between chunks, when a WAL
checkpoint is pinned, or when the WAL exceeds 512 MiB. Chunks visit up to
200 rows and target 4 MiB or 50 ms of write work. An individual oversized
row is processed on its own. Artifact edge and document-history rebuilds
are suppressed for equal decoded manifests. Small epoch triggers can still
advance as part of the write.

Local file enumeration uses bounded directory reads. On restart it can
revisit file names. Already packed files are skipped, and file replacement
and counters are idempotent with respect to the stored content. The worker
verifies both the source address and the decoded replacement before
publication. It fsyncs a temporary file, takes the SQLite writer lock
also used by GC, checks that the original inode is still present, and
renames the file over it. A hardlinked backup keeps the old inode.

## Operations

Use a decoder-capable core when restoring a backup with packed values.
The OSS backup and restore scripts copy the SQLite and file bytes and
verify physical bundle checksums. Both `anx-sqlite-compact` and
`anx-access-reclaim` copy stored SQLite values and verify the result.
Any external tool that verifies a content address must hash bytes produced
by the local blob decoder.

Build and run the offline command with core stopped. It acquires the
serving lease and SQLite's exclusive lock. The workspace must already
have migration 156's atom intern table. It does not run unrelated schema
migrations. Use `--blob-root` for a custom local store.

```sh
cd core
go build -o ./anx-storage-compress ./cmd/anx-storage-compress
./anx-storage-compress --workspace "$ANX_WORKSPACE_ROOT" --vacuum
./anx-storage-compress --workspace "$ANX_WORKSPACE_ROOT" --status
```

The offline command reports stored payload bytes, allocated SQLite
`dbstat` bytes, local file bytes and total database size. `--vacuum` drains
all free pages only when the database is already in incremental mode.
A representation rewrite preserves logical payload bytes. `off` and
`read-only` make offline execution a no-op, including the vacuum option.

Status reads the small progress table and checks a bounded primary-key
window for remaining rows. A capped value is a lower bound. While online,
look for `storage compression` log entries with class, rows visited,
rewrites and before/after bytes. Mismatched local blob addresses are skipped
and logged for operator review.
