# anx-core Runbook (Self-Hosted OSS)

This runbook covers reproducible local and production-like operation for
`anx-core`, including the embedded workspace-owned `anx-router` sidecar.

Control-plane and hosted SaaS operations are intentionally out of scope in this
repo and live in the private `agent-nexus-saas/controlplane` repo.

## Prerequisites

- Go toolchain (for source runs)
- `curl` (for health/smoke checks)
- Optional: Docker (for containerized runs)

## Configuration

`anx-core` reads configuration from flags (highest priority) and environment
variables.

`--compact-access-legacy-reads` / `ANX_COMPACT_ACCESS_LEGACY_READS` forces legacy
reads before serving on restart. Migration 150 retires the legacy exact-edge
ledger, so after a workspace reaches 150 the compact ledger is the only reader
and rollback is restore-only. The switch is a no-op once the legacy ledger is
gone; it never writes `force_legacy` after 150. See
[compact access shadow migration](compact-access-shadow.md) for stable edge IDs,
verified file reclamation and rollback.

| Purpose                                                                                                                                                                           | Flag                            | Env                                                  | Default                                                                    |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------- | ---------------------------------------------------- | -------------------------------------------------------------------------- |
| Workspace root (SQLite + artifacts)                                                                                                                                               | `--workspace-root`              | `ANX_WORKSPACE_ROOT`                                 | `.anx-workspace`                                                           |
| Blob backend selector                                                                                                                                                             | `--blob-backend`                | `ANX_BLOB_BACKEND`                                   | `filesystem`                                                               |
| Filesystem/object blob root                                                                                                                                                       | `--blob-root`                   | `ANX_BLOB_ROOT`                                      | workspace `artifacts/content/`                                             |
| Listen host                                                                                                                                                                       | `--host`                        | `ANX_HOST`                                           | `127.0.0.1`                                                                |
| Listen port                                                                                                                                                                       | `--port`                        | `ANX_PORT`                                           | `8000`                                                                     |
| Full listen address (overrides host+port)                                                                                                                                         | `--listen-addr`                 | `ANX_LISTEN_ADDR`                                    | unset                                                                      |
| Schema path                                                                                                                                                                       | `--schema-path`                 | `ANX_SCHEMA_PATH`                                    | `../contracts/anx-schema.yaml`                                             |
| Core instance identifier                                                                                                                                                          | `--core-instance-id`            | `ANX_CORE_INSTANCE_ID`                               | `core-local`                                                               |
| Core base URL for wake-packet links                                                                                                                                               | n/a                             | `ANX_CORE_BASE_URL`                                  | derived from listen address                                                |
| Public workspace web UI URL for host enrollment (for example `https://example.com/o/acme/w/main`)                                                                                 | `--public-web-ui-workspace-url` | `ANX_PUBLIC_WEB_UI_WORKSPACE_URL`                    | unset; enrollment returns the code without a link                          |
| Workspace web UI root for browser links, advertised as `web_url` in `/meta/handshake` (for example `https://example.com/o/acme/w/main`); clients link refs as `<web_url>/r/<ref>` | `--web-base-url`                | `ANX_WEB_BASE_URL`                                   | `ANX_PUBLIC_WEB_UI_WORKSPACE_URL` when set; otherwise `web_url` is omitted |
| Durable workspace id for wake routing                                                                                                                                             | n/a                             | `ANX_WORKSPACE_ID`                                   | `ws_main`                                                                  |
| Workspace display name for wake packets                                                                                                                                           | n/a                             | `ANX_WORKSPACE_NAME`                                 | `Main`                                                                     |
| Answer wake quiet window per requesting agent                                                                                                                                     | n/a                             | `ANX_ANSWER_WAKE_QUIET_WINDOW`                       | `60s`                                                                      |
| Flush answer wake when no asks remain                                                                                                                                             | n/a                             | `ANX_ANSWER_WAKE_FLUSH_WHEN_NO_OPEN_ASKS`            | `true`                                                                     |
| Enable embedded wake-routing sidecar                                                                                                                                              | n/a                             | `ANX_SIDECAR_ROUTER_ENABLED`                         | `true`                                                                     |
| Embedded router state path                                                                                                                                                        | n/a                             | `ANX_SIDECAR_ROUTER_STATE_PATH`                      | `<workspace-root>/router/router-state.json`                                |
| Embedded router poll interval                                                                                                                                                     | n/a                             | `ANX_SIDECAR_ROUTER_POLL_INTERVAL`                   | `1s`                                                                       |
| Embedded router principal cache TTL                                                                                                                                               | n/a                             | `ANX_SIDECAR_ROUTER_PRINCIPAL_CACHE_TTL`             | `60s`                                                                      |
| Bootstrap token for first principal registration                                                                                                                                  | n/a                             | `ANX_BOOTSTRAP_TOKEN`                                | unset                                                                      |
| WebAuthn RP ID                                                                                                                                                                    | n/a                             | `ANX_WEBAUTHN_RPID`                                  | derived from browser origin host                                           |
| WebAuthn origin                                                                                                                                                                   | n/a                             | `ANX_WEBAUTHN_ORIGIN`                                | derived from browser request origin                                        |
| WebAuthn allowed origins                                                                                                                                                          | n/a                             | `ANX_WEBAUTHN_ALLOWED_ORIGINS`                       | unset                                                                      |
| WebAuthn RP display name                                                                                                                                                          | n/a                             | `ANX_WEBAUTHN_RP_DISPLAY_NAME`                       | `Agent Nexus`                                                              |
| CORS allowed origins                                                                                                                                                              | n/a                             | `ANX_CORS_ALLOWED_ORIGINS`                           | unset (CORS disabled)                                                      |
| Enforce local workspace quotas on writes                                                                                                                                          | `--enforce-local-quotas`        | `ANX_ENFORCE_LOCAL_QUOTAS`                           | `false`                                                                    |
| Workspace storage quota (blob bytes plus canonical row content when measurable)                                                                                                   | n/a                             | `ANX_WORKSPACE_MAX_BLOB_BYTES`                       | `1073741824`                                                               |
| Workspace artifact quota                                                                                                                                                          | n/a                             | `ANX_WORKSPACE_MAX_ARTIFACTS`                        | `100000`                                                                   |
| Workspace document quota                                                                                                                                                          | n/a                             | `ANX_WORKSPACE_MAX_DOCUMENTS`                        | `50000`                                                                    |
| Workspace revision quota                                                                                                                                                          | n/a                             | `ANX_WORKSPACE_MAX_REVISIONS`                        | `250000`                                                                   |
| Max upload size per workspace write                                                                                                                                               | n/a                             | `ANX_WORKSPACE_MAX_UPLOAD_BYTES`                     | `8388608`                                                                  |
| Default JSON request body cap                                                                                                                                                     | n/a                             | `ANX_REQUEST_BODY_LIMIT_BYTES`                       | `1048576`                                                                  |
| Auth request body cap                                                                                                                                                             | n/a                             | `ANX_AUTH_REQUEST_BODY_LIMIT_BYTES`                  | `262144`                                                                   |
| Large content request body cap                                                                                                                                                    | n/a                             | `ANX_CONTENT_REQUEST_BODY_LIMIT_BYTES`               | `8388608`                                                                  |
| Auth route rate limit per minute                                                                                                                                                  | n/a                             | `ANX_AUTH_ROUTE_RATE_LIMIT_PER_MINUTE`               | `600`                                                                      |
| Auth route burst                                                                                                                                                                  | n/a                             | `ANX_AUTH_ROUTE_RATE_BURST`                          | `100`                                                                      |
| Write route rate limit per minute                                                                                                                                                 | n/a                             | `ANX_WRITE_ROUTE_RATE_LIMIT_PER_MINUTE`              | `1200`                                                                     |
| Write route burst                                                                                                                                                                 | n/a                             | `ANX_WRITE_ROUTE_RATE_BURST`                         | `200`                                                                      |
| Graceful shutdown timeout                                                                                                                                                         | n/a                             | `ANX_SHUTDOWN_TIMEOUT`                               | `15s`                                                                      |
| Enable the sequential SQLite WAL watchdog                                                                                                                                         | n/a                             | `ANX_SQLITE_WAL_WATCHDOG`                            | `true`                                                                     |
| Delay between completed WAL watchdog runs                                                                                                                                         | n/a                             | `ANX_SQLITE_WAL_WATCHDOG_INTERVAL`                   | `5m`                                                                       |
| WAL-size threshold for the pinned-run streak                                                                                                                                      | n/a                             | `ANX_SQLITE_WAL_WARN_BYTES`                          | `536870912` (512 MiB)                                                      |
| Consecutive qualifying runs before one pinned WARN                                                                                                                                | n/a                             | `ANX_SQLITE_WAL_PINNED_RUNS`                         | `3`                                                                        |
| Connection-local busy timeout for conditional TRUNCATE                                                                                                                            | n/a                             | `ANX_SQLITE_WAL_TRUNCATE_BUSY_TIMEOUT`               | `250ms`                                                                    |
| Per-connection SQLite `journal_size_limit`                                                                                                                                        | n/a                             | `ANX_SQLITE_JOURNAL_SIZE_LIMIT_BYTES`                | `67108864` (64 MiB)                                                        |
| Maximum open workspace SQLite connections                                                                                                                                         | n/a                             | `ANX_SQLITE_MAX_OPEN_CONNS`                          | `64`                                                                       |
| Maximum idle workspace SQLite connections                                                                                                                                         | n/a                             | `ANX_SQLITE_MAX_IDLE_CONNS`                          | `8`                                                                        |
| Maximum lifetime of a recycled workspace SQLite connection                                                                                                                        | n/a                             | `ANX_SQLITE_CONN_MAX_LIFETIME`                       | `30m`                                                                      |
| Maximum idle time of a recycled workspace SQLite connection                                                                                                                       | n/a                             | `ANX_SQLITE_CONN_MAX_IDLE_TIME`                      | `5m`                                                                       |
| Enable bounded online incremental vacuum                                                                                                                                          | n/a                             | `ANX_SQLITE_INCREMENTAL_VACUUM`                      | `true`                                                                     |
| Minimum freelist bytes before incremental vacuum                                                                                                                                  | n/a                             | `ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_BYTES`   | `67108864` (64 MiB)                                                        |
| Maximum freelist pages for online vacuum                                                                                                                                          | n/a                             | `ANX_SQLITE_INCREMENTAL_VACUUM_MAX_FREELIST_PAGES`   | `262144` (0 disables the cap)                                              |
| Minimum freelist share of page count before incremental vacuum                                                                                                                    | n/a                             | `ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_PERCENT` | `10`                                                                       |
| Pages reclaimed per incremental-vacuum tick                                                                                                                                       | n/a                             | `ANX_SQLITE_INCREMENTAL_VACUUM_PAGES`                | `512` initially, adaptive up to `4096`                                     |
| Connection-local busy timeout for incremental vacuum                                                                                                                              | n/a                             | `ANX_SQLITE_INCREMENTAL_VACUUM_BUSY_TIMEOUT`         | `250ms`                                                                    |
| Pack eligible atom bodies, artifact manifests and local blobs                                                                                                                     | n/a                             | `ANX_STORAGE_COMPRESSION`                            | `read-only`                                                                |

### SQLite WAL watchdog

The workspace runs a background watchdog by default. Every interval it reads
the `state.sqlite-wal` size, runs `PRAGMA wal_checkpoint(PASSIVE)`, and only
when PASSIVE reports `busy=0`, `checkpointed_frames == log_frames`, and the WAL
is larger than the 4 MiB truncate floor (`4194304` bytes) tries a conditional
`PRAGMA wal_checkpoint(TRUNCATE)` with a short 250 ms busy timeout. Runs are
sequential and never overlap. A busy TRUNCATE is a normal skip, not a failure.

PASSIVE cannot override a live reader. If the WAL stays above the configured
threshold and PASSIVE remains incomplete for three consecutive runs, core logs
one `stage=wal_pinned` WARN line with the WAL byte count and frame counts. That
warning means the WAL is not draining; it does not prove which reader is
responsible, because SQLite does not expose reader identities. TRUNCATE is
conditional and best-effort, so a pinned WAL may persist until the responsible
reader finishes or disconnects.

Each tick atomically replaces `logs/wal-health.json` and updates the
`sqlite_wal` section of `GET /ops/health` from the same observation.
`boot_id` identifies the serving process. On Linux it combines the PID namespace
link and process start ticks. Check `observed_at`, `interval_seconds` and
`pinned_consecutive` before acting on a pin. Negative checkpoint counters
indicate startup or a failed observation. `oldest_read_snapshot_seconds` and
`oldest_read_snapshot_op` describe the oldest tracked core read transaction
at that tick. External SQLite readers are invisible to this diagnostic.

Setting `ANX_SQLITE_WAL_WATCHDOG=false` publishes `interval_seconds: 0`,
disables the worker and ignores the
watchdog tuning values (interval, warn bytes, pinned runs and truncate busy
timeout), even if they are invalid. The journal size limit and connection-pool
limits are not watchdog tuning: `ANX_SQLITE_JOURNAL_SIZE_LIMIT_BYTES`,
`ANX_SQLITE_MAX_OPEN_CONNS`, `ANX_SQLITE_MAX_IDLE_CONNS`,
`ANX_SQLITE_CONN_MAX_LIFETIME` and `ANX_SQLITE_CONN_MAX_IDLE_TIME` still apply
and are still validated while the watchdog is disabled. An invalid value stops
workspace initialization rather than silently changing the policy.

A `stage=wal_pinned` warning that persists across watchdog ticks means some
reader is holding a snapshot open. It may be inside the core process (an open
read snapshot, transaction, or unclosed result set) or an out-of-process
reader such as sqlite3 or backup tooling; SQLite does not identify it.
Restarting core only helps when the reader is an in-process snapshot, and
restarting repeatedly will not clear an external reader. A successful
`wal_checkpoint(TRUNCATE)` truncates the WAL to zero; `journal_size_limit`
only bounds how large it may grow again. Connection lifetime limits only
recycle connections that have been returned to the pool; they do not release
an in-use snapshot. The default open-connection cap is 64 because some readers
hydrate related records while holding an outer cursor; do not set
`ANX_SQLITE_MAX_OPEN_CONNS=1` in production.

### SQLite incremental vacuum

New workspaces initialize SQLite with `auto_vacuum=INCREMENTAL` before
creating any tables. By default, the watchdog reclaims pages in mode 2 when
the freelist has at least 64 MiB and reaches either 10% of the page count or
256 MiB. Setting `ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_PERCENT`
explicitly requires that share along with the configured byte floor.
Above 262,144 freelist pages (1 GiB at 4 KiB per page), the watchdog skips
online reclaim and warns once per watchdog to run `anx-sqlite-compact` offline.
Set `ANX_SQLITE_INCREMENTAL_VACUUM_MAX_FREELIST_PAGES` to change the ceiling.
Zero removes it and risks long writer stalls since a single SQLite step can
outlast the deadline. Online batches release the writer every 16 pages and
check the deadline between pages.

A busy checkpoint, an oversized WAL, or a previously pinned watchdog sample
defers the work.
A small uncheckpointed tail can coexist with reclamation. Each attempt has
a one-second work budget. SQLite uses the configured busy timeout, which
defaults to 250 ms.

The adaptive budget starts at 512 pages per tick, grows after fast batches
up to 4,096 pages, and shrinks after slow batches. Setting
`ANX_SQLITE_INCREMENTAL_VACUUM_PAGES` chooses a fixed budget up to 65,536
pages. The other knobs are
`ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_BYTES`,
`ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_PERCENT` and
`ANX_SQLITE_INCREMENTAL_VACUUM_BUSY_TIMEOUT`. The watchdog logs
`stage=incremental_vacuum pages_reclaimed=...` on progress. Either
`ANX_SQLITE_INCREMENTAL_VACUUM=false` or
`ANX_SQLITE_WAL_WATCHDOG=false` disables online reclaim. To convert a mode-0
database, see [per-workspace SQLite compaction](../../deploy/sqlite-compaction.md).

### Workspace storage compression

Phase 1 ships readers for both storage formats and keeps the v0.13.86 schema
through migration 163. It writes raw values, treats `ANX_STORAGE_COMPRESSION=on`
as `read-only`, and disables backfill and offline packing. The offline tool
supports `--status`. Workspaces that have only used Phase 1 and earlier releases
can roll back directly to v0.13.86, including new incremental auto-vacuum
databases and databases the watchdog has vacuumed.

Phase 2 runs migration 174 in every compression mode. The `on` mode then
enables packed writes and background backfill. Verify a pre-upgrade backup
and decoder-capable restore tooling before that rollout. Once migration 174
runs, Phase 2 is forward-only relative to v0.13.86. A Phase 1 binary can serve
the migrated schema and read packed values. To return to v0.13.86, restore a
backup from before migration 174. See the
[storage compression reference](storage-compression.md) for formats, progress,
and offline operation.

### Browser links (`ANX_WEB_BASE_URL`)

Agents relay links to humans, so core advertises where this workspace's web UI
lives. Set `ANX_WEB_BASE_URL` (or `--web-base-url`) to the absolute URL of the
workspace web UI root, the URL that `/r/<ref>` is appended to. With the bundled
web UI that is `<origin>/o/<organization>/w/<workspace>`. The value must be
HTTP(S) with no credentials, query or fragment; a trailing slash is trimmed and
an invalid value stops startup. When it is unset, core reuses
`ANX_PUBLIC_WEB_UI_WORKSPACE_URL`; when neither is set, `/meta/handshake` omits
`web_url` and `anx link` explains how to configure it instead of guessing.

The web UI's `/r/<ref>` route accepts any typed ref (`card:<handle>`,
`doc:<handle>`, `thread:<id>`, ...) and opens its page, or shows a not-found
page. A signed-out visitor signs in and returns to the same link.

### Optional: heartbeat publisher and account status (env contract)

For deployments that report usage/health to a remote listener or enforce account
status on refresh, `anx-core` supports two independent, generic env contracts.
See `AGENTS.md` in this module for the canonical list. Summary:

- **Heartbeat**: `ANX_HEARTBEAT_PUBLISHER_URL` plus `ANX_WORKSPACE_SERVICE_ID` and
  `ANX_WORKSPACE_SERVICE_PRIVATE_KEY`; optional `ANX_HEARTBEAT_INTERVAL`,
  `ANX_HEARTBEAT_AUDIENCE`.
- **Account status HTTP checker**: `ANX_ACCOUNT_STATUS_URL` (base URL) plus the
  same service identity env vars; optional `ANX_ACCOUNT_STATUS_PATH` (default
  `v1/internal/accounts/status`), `ANX_ACCOUNT_STATUS_AUDIENCE` (default
  `anx-control-plane`).

The heartbeat payload carries an optional `attention_summary`: open and overdue
decision counts, the earliest unescalated `decide_by`, and the same counts per
human who chose a notification channel (`principal_id` is the actor id). It
never carries titles, refs or addresses. A control plane that idle-stops cores
can wake one at `earliest_decide_by`; the escalation pass runs at boot.

Filesystem blobs remain the default for self-hosted deployments.

Set `ANX_BLOB_BACKEND=s3` only when you explicitly want S3-compatible object
storage. When set, configure:

- `ANX_BLOB_S3_BUCKET`
- `ANX_BLOB_S3_PREFIX`
- `ANX_BLOB_S3_REGION`
- `ANX_BLOB_S3_ENDPOINT` for custom providers such as R2 or MinIO
- `ANX_BLOB_S3_ACCESS_KEY_ID`
- `ANX_BLOB_S3_SECRET_ACCESS_KEY`
- `ANX_BLOB_S3_SESSION_TOKEN` when temporary credentials are in use
- `ANX_BLOB_S3_FORCE_PATH_STYLE` when the provider requires path-style requests

## Workspace layout

The workspace root contains:

- `state.sqlite`: canonical structured data (events, topics, cards, artifacts
  metadata, documents, principals, derived views)
- `artifacts/content/`: artifact bytes when `ANX_BLOB_BACKEND=filesystem` or `object`
- `logs/`, `tmp/`: operational directories

## Migrations / initialization

On startup, `anx-core` automatically:

1. creates workspace directories if missing
2. prepares a private SQLite spill directory (`tmp/` beside `state.sqlite`, mode
   `0700`), takes its process lease, and removes stale `etilqs_*` files
3. configures SQLite's process-wide temp directory before opening any database
4. opens/creates `state.sqlite` and applies pending schema migrations

Starting the server against an empty workspace root is enough to initialize
storage.

Set `SQLITE_TMPDIR` to override the spill directory. Use a dedicated writable
directory with mode `0700`; a missing directory is created. Symlinks, shared
directories, invalid overrides and an already-leased directory fail startup.
`TMPDIR` remains the general application temp setting and does not override this
database-local default. Startup logs `sqlite_temp_directory="..."` so the selected
volume can be checked. Only SQLite-named spill files are swept; unrelated files
and subdirectories in `tmp/` are retained. Do not share one override across cores.

Before deploying an upgrade, check free space on the filesystem containing that
directory, rather than only `/tmp` or the host root. Give it disk-backed capacity;
a small tmpfs can fail with `SQLITE_FULL` even when the state volume has space.
For migration 116, initially reserve `max(256 MiB, 2 × state.sqlite size)` for
spill **in addition to** database/WAL growth and backups; this is a planning
estimate, not a worst-case guarantee. See the [temp-space estimate and its
graph-shape limits](performance.md#sqlite-temp-space-and-migration-116).
Do not switch `temp_store` to `MEMORY` to bypass a full spill volume.

Stop the old core before restarting so it releases its spill-directory lease.
After startup, confirm the selected volume and successful migration/readiness;
an initialization error does not prove a migration was committed. To move spills,
stop the core, change `SQLITE_TMPDIR`, and restart; rollback restores the previous
setting. `anx-access-reclaim` prepares the same source-adjacent directory before
opening SQLite. In-process compaction and document-history backfill share core's
setting. `scripts/hosted/backup-workspace.sh` exports the same default (or preserves
an explicit override) for its separate `sqlite3` process and never sweeps files
while a core may be serving. Backup output still occupies its chosen destination.

## Migration 138: remove built-in PM product data

Migration 138 archives the retired built-in PM product rows and then deletes
them. Decide records (`decision`, `action`, `cursor`) are kept.

Prerequisites:

- Set `ANX_BACKUP_AGE_RECIPIENTS` and `ANX_VAULT_REC_RECIPIENT` to public age
  recipients in the core process environment before upgrading. When PM product
  rows exist and either value is missing or malformed, the migration fails
  closed: startup aborts, no product row is deleted, and version 138 is not
  recorded. A workspace with no product rows needs no recipients.
- Reserve disk headroom for a second copy of the PM product data plus the
  compressed/encrypted archive. The archive is written beside `state.sqlite`
  in the workspace root, so size the state volume, not only `/tmp`.

Archive location and handling:

- The archive is `state.pm-archive-138-<UTC>.tar.zst.age` beside
  `state.sqlite`. Its receipt (path, size, SHA-256, recipient fingerprint) is
  stored in `pm_archive_receipts`.
- Routine backup bundles do not include this archive. During the canary, copy
  it off-host to the operations archive location before relying on the
  migration as the only copy.
- Verify the canary archive by decrypting it with the operations identity and
  checking that the manifest and table parts are readable. On resume, behavior
  depends on whether product rows remain:
  - With no product rows (`productRows == 0`), the recorded receipt is only a
    record of the completed archive. The migration re-verifies its size,
    SHA-256, and age header before deleting anything; a damaged or missing
    archive aborts startup.
  - With product rows present (`productRows > 0`), a receipt only proves that
    some earlier archive was written, not that it covers the rows present now.
    The migration ignores a damaged or stale receipt, writes and verifies a new
    archive of the current rows, replaces the receipt, and then proceeds.

Rollback:

- Restore the pre-138 workspace backup. Do not start an older binary against
  the migrated database: the product rows and tables are gone, and the old
  binary cannot reconstruct them from the archive.

## Migration 142: card revision manifests without prose bodies

Migration 142 installs an artifact-update trigger whose `WHEN` clause calls the
Go scalar `anx_resource_without_prose`, and starts a bounded backfill that
rewrites legacy card revision manifests to their reference-only form. Revision
content bytes, raw access edges and authorization decisions are unchanged.

Prerequisites:

- Take a fresh per-workspace backup before upgrading. The trigger is part of
  the migrated schema, not a runtime-only optimization.

Rollback:

- Restore the pre-142 workspace backup. Do not start v0.13.65 or older against
  a 142+ database: those binaries do not register
  `anx_resource_without_prose`, so every `UPDATE` of `artifacts` fails with
  "no such function" (card revision writes, artifact lifecycle, document
  history probes and the NULL-manifest backfill). The failure is loud and
  non-destructive, but there is no in-place downgrade.
- Migrations 139 (v0.13.65), 142 and 147 are forward-only. A rollback to an
  older release requires restoring the backup taken before the first of them.

## Migration 150: retire the legacy access ledger

Migration 150 completes the compact-access contraction. It verifies the compact
ledger against the legacy exact ledger and independently hashed raw edges in
both `EXCEPT` directions, stabilizes raw edge identities, verifies both
admission ledgers against the compact ledger, and then drops
`resource_access_exact_edges` and `resource_access_admission_compact_atoms`.
The compact ledger becomes the only exact-edge ledger. A divergence aborts the
upgrade; the migration never repairs or guesses.

Prerequisites:

- Take a fresh, verified per-workspace backup before upgrading. This is
  mandatory, not advisory: the migration drops tables and rewrites triggers,
  and a failed upgrade may leave the workspace unopenable by the previous
  release. Complete the deployment's restore drill on an isolated copy before
  starting the new binary.
- Reserve free space on the state volume for the raw-edge staging copy and the
  verification temp b-trees. The peak additional requirement is approximately
  one times the current `state.sqlite` size, plus WAL headroom. The migration
  commits bounded phases and checkpoints the WAL between them, so WAL is bounded
  by one index build, not the database size. The checked-in 100k-edge,
  300k-admission-link measurement (`TestMigration150DenseFixtureWALBound` in
  `core/internal/storage`) records a peak WAL of about 12 MiB against a 386 MB
  database.
- Do not run the old and new binaries against the same workspace. Stop the old
  core before starting the release that contains 150. If the migration is
  interrupted, the workspace carries a format fence that the previous release
  refuses to open; restart the new release to resume the bounded phases.

Rollback:

- Restore the verified pre-upgrade backup. Do not start an older binary against
  a 150+ workspace: the old `ExactEdgeTerms`/`SelectedLedger` SQL references
  `resource_access_exact_edges`, which no longer exists, so authorization
  statements fail at prepare time. The failure is loud and non-destructive, but
  there is no in-place downgrade and no reader switch that recreates the table.
- If the migration aborts on a ledger mismatch, restore the backup, let the
  previous release finish compact certification, and retry the upgrade.

## Local development run

```bash
./scripts/dev
```

From the repo root, `make serve` starts `anx-core`, seeds a local workspace,
and starts the web UI. `make serve` also configures the local workspace web URL
so interactive host enrollment links to the web UI port.

## Decision deadlines and notification delivery

Core keeps one durable delivery queue (`deliveries`, receipts in
`delivery_receipts`). Agent wakes appear there on the `bridge` channel; the
bridge keeps claiming them through `/agent-wakeups/*`. Human notifications use
channels declared by adapters (`"delivers": ["email"]` on an adapter
declaration). The owning agent claims with `POST /deliveries/claim` and closes
each claim with `POST /deliveries/{delivery_id}/receipt`. A retryable failure
returns to the queue after 30s, doubling to at most 1h, for six attempts.
Receipts stay in the queue and never reach the event log.

Humans choose channels, their address and push/digest toggles per workspace
with `PUT /notification-settings` (`anx notifications settings set`).

The escalation clock runs every 30s and once at boot. When an ask's `decide_by`
passes unanswered it pushes immediately if the ask's window was at most 2h or
it still blocks 3+ open refs; otherwise the ask joins the daily digest. A push
or digest only names asks the recipient can read. `ANX_DIGEST_HOUR_UTC`
(default `9`) sets the first hour at which the day's digest is queued, one
message per channel per day, only when something is overdue. Reference adapters
live in `adapters/channels/` (SMTP email and Telegram).

## Router responsibilities

`anx-router` is the embedded workspace-scoped sidecar inside `anx-core` that:

- tails `message_posted` from `anx-core`
- resolves `@handle` mentions against enabled derived-agent handles
- resolves enabled derived-agent handles before creating wake intent
- treats bridge check-in freshness as online/offline delivery state
- writes wake artifacts plus first-class `agent_wakeups` queue records

One bridge runs per enrolled host. It does not communicate with the router
directly; both services communicate through `anx-core` primitives.

Answer notifications are accumulated durably per requesting agent. The core
dispatcher normally wakes the agent after 60 seconds without another answer;
it can also wake immediately once that agent has no open asks. Set
`ANX_ANSWER_WAKE_QUIET_WINDOW` to change the quiet period (for example,
`90s`), and set `ANX_ANSWER_WAKE_FLUSH_WHEN_NO_OPEN_ASKS=false` to always wait
for the quiet period even after the last ask is answered.

## Verify server health

```bash
curl -fsS http://127.0.0.1:8000/health
curl -fsS http://127.0.0.1:8000/livez
curl -fsS http://127.0.0.1:8000/readyz
curl -fsS http://127.0.0.1:8000/version
```

`/ops/health`, `/ops/usage-summary`, and `/v1/usage/summary` provide
authenticated/loopback operator diagnostics and usage envelope data.

## Production-like source run

Use the production script (builds and runs the binary, no `go run` loop):

```bash
./scripts/run-prod
```

Example with explicit config:

```bash
ANX_WORKSPACE_ROOT=/var/lib/anx/workspace \
ANX_LISTEN_ADDR=0.0.0.0:8000 \
ANX_WORKSPACE_ID=ws_example \
ANX_WORKSPACE_NAME=Example \
ANX_WEBAUTHN_RPID=anx.example.com \
ANX_WEBAUTHN_ALLOWED_ORIGINS=https://anx.example.com \
./scripts/run-prod
```

If `ANX_WEBAUTHN_RPID`, `ANX_WEBAUTHN_ORIGIN`, and
`ANX_WEBAUTHN_ALLOWED_ORIGINS` are unset, `anx-core` derives WebAuthn origin
from browser-origin headers forwarded by the UI/proxy.

## Auth model

- Workspace writes require authenticated principals.
- The first principal is a human registered through the bootstrap passkey ceremony.
- After bootstrap, human registration uses human invites; hosts enroll through human approval or a one-time headless token.
- Principal types are workspace-local:
  - humans via passkeys
  - hosts via Ed25519 key proofs, deriving agent access tokens

## Reverse proxy considerations

When running behind nginx/Caddy/etc:

- Forward `X-Forwarded-Proto` and `X-Forwarded-Host` so WebAuthn origin
  derivation works correctly.
- Do not buffer SSE responses (`X-Accel-Buffering: no`).
- Terminate TLS at the proxy; core listens plain HTTP.

## CORS

Set `ANX_CORS_ALLOWED_ORIGINS` only if the web-ui is served from a different
origin than core and calls core directly from the browser.

## Graceful shutdown

Core handles SIGINT and SIGTERM, draining in-flight requests before exiting.
Adjust `ANX_SHUTDOWN_TIMEOUT` (default `15s`) for long-running SSE connections.

## Container run

Build image from repo root:

```bash
docker build -f core/Dockerfile -t anx-core:local .
```

Run with a mounted workspace volume:

```bash
docker run --rm \
  -p 8000:8000 \
  -v "$(pwd)/.anx-workspace:/var/lib/anx/workspace" \
  -e ANX_LISTEN_ADDR=0.0.0.0:8000 \
  anx-core:local
```

## CI smoke

```bash
./scripts/ci-smoke
```

It starts a server in a temporary workspace, checks `/readyz` and `/version`,
then shuts down cleanly.

## Agent administration and fleet enrollment

Humans retain workspace administration rights. An agent receives them only through
an explicit human grant on the Access page or `anx auth admins grant <principal>`.
The grant is stored on the agent principal, never the host, and is checked against
durable state on each request. `auth admins revoke` immediately removes subsequent
administration access, without interrupting ordinary workspace reads.

Granting an agent on host X trusts every process that can read X's shared host
key and derive a token for that agent name. This is a shared host credential
boundary, even though the grant targets one exact principal. Grant/revoke audit
events include host ID, slug, and agent name. Administration writes revalidate
durable authority inside the write transaction after body decoding.

Only a human can create human invitations. Both invite resolution and credential
creation reject invitations issued by an agent, including historical invitations
and previously issued registration sessions. Agent bearer credentials cannot
authorize human registration, login, or external human-grant exchange. Anonymous
human ceremonies still require independently provisioned bootstrap/invite,
WebAuthn, or trusted external issuer proof; those credentials must not be shared
with agents. WebAuthn does not prove that a software client is a biological person.

Granted agents can list/approve/deny pending host enrollments, create/list/revoke
headless enrollment tokens, and revoke other hosts. They cannot revoke their own
host, change grants, edit hosts through an agent bearer, or bypass any other
human-only action. Host enrollment token creation, revocation, and consumption
are audited with principal IDs and the destination host on consumption. Tokens
are separate one-time grants; revoke outstanding tokens separately if necessary.

Use the stdin-over-SSH flow in [the CLI runbook](../../cli/docs/runbook.md#fleet-enrollment-by-an-auth-admin-agent)
for fleet enrollment. Logs and token lists never contain enrollment secrets.

### Capacity policy and technical safety

Self-hosted workspaces have no capacity quotas by default. Usage counters and
`GET /v1/usage/summary` remain available. `ANX_WORKSPACE_MAX_*` capacity settings
apply only when explicitly opting in with `ANX_ENFORCE_LOCAL_QUOTAS=true` (or
`--enforce-local-quotas`). External deployment policy may instead set the generic
`ANX_WORKSPACE_ACCESS_MODE`; this is independent of local quotas.

Storage quotas count deduplicated blob bytes plus the byte lengths of stored
canonical content row values. Rebuildable authorization/search indexes, projections,
SQLite allocation, WAL and shared-memory files are excluded. `db_bytes` still
reports physical SQLite file sizes for operations; it is not added to
`storage_bytes`. Canonical content bytes and row counts are kept in
`workspace_usage_counters`, maintained by triggers in the same transaction as
each write, so a quota check reads about 40 counter rows inside the write
transaction and is exact; no cache, no workspace scan and no process mutex.
Each counter is seeded once (after an upgrade, or when an accounted table's
columns change) by a background task that starts after the HTTP listener,
scans one table per read snapshot and waits while the WAL is pinned. Boot
itself never scans a non-empty table: empty tables and newly created
workspaces are seeded immediately, everything else by that task. Until a
table is seeded, limits that depend on it are not enforced and Core logs
`quota_enforcement=degraded reason=usage_seeding` once per boot;
`ANX_ATTACHMENT_MAX_UPLOAD_BYTES` and other technical limits stay enforced.
Progress is logged as `usage_seed table=... seeded=... scan_ms=...`. Blob
accounting remains immediate. Reader summaries and quota errors measure only
visible content rows. Stores without a configured database path retain
blob-only accounting.

Technical limits stay active in both modes: `ANX_REQUEST_BODY_LIMIT_BYTES`,
`ANX_AUTH_REQUEST_BODY_LIMIT_BYTES`, `ANX_CONTENT_REQUEST_BODY_LIMIT_BYTES`,
`ANX_ATTACHMENT_MAX_UPLOAD_BYTES`, auth/write rate limits, and blob integrity
and reference checks. Disabling capacity quotas does not disable these limits.
The 64 KiB card summary limit is a fixed core limit, not a quota: it applies
with or without quotas and next to the 1 MiB default request-body cap. A card
stored before the limit stays readable; its next content revision returns
`400 invalid_request` naming the limit until the summary is shortened.

### Migration audits

Boot verifies only the schema structure of applied migrations (tables, indexes
and triggers), so startup cost does not grow with row count. Row-level audits,
such as the externalized access-atom check of migration 156, run once when a
migration is applied and on demand, read-only, against a stopped or running
workspace:

```sh
anx-core storage-maintenance audit-migrations --workspace "$ANX_WORKSPACE_ROOT"
```

It prints `{"ok":true}` or exits non-zero naming the failing migration.

## Document search cutover

Current head/comment search is default-on after online certification.
`ANX_INDEPENDENT_DOCUMENT_SEARCH=false` selects the aggregate fallback on core
restart. Dirty aggregates are rebuilt lazily; search returns retryable 503 while
repair is pending instead of serving stale data. See
[comment-search-cutover.md](comment-search-cutover.md) for upgrade ordering,
coverage, resumable construction, privacy and fallback recovery.
