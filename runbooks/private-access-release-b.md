# Private access index Release B rollout

**Draft. Do not merge or run a production cutover.** The drop and post-drop
startup gates remain closed. The audit tracks 16 consumer rows. Four are
migrated, ten are partial, one (purge and handle reservation) is unfinished,
and one is pre-drop only. [Legacy consumer audit](../core/docs/specs/legacy-access-consumers.md)

## Inspect an initialized workspace

Run from a human operator shell with access to the workspace directory.
Use the local binary. Use `anx-core storage-maintenance access-index`
for mode changes and the authenticated status endpoint for comparison counters.

```sh
anx-core storage-maintenance drop-legacy-access-index status --workspace "$ANX_WORKSPACE_ROOT"
anx-core storage-maintenance drop-legacy-access-index plan \
  --workspace "$ANX_WORKSPACE_ROOT" --backup "$ANX_VERIFIED_BACKUP"
```

Plan shows the database and freelist bytes, the user-data B-tree bytes and
their share of allocated pages, the candidate legacy objects and their
bytes, and the incremental vacuum page budget. Status reports mode and
workspace readiness without sizing the tables or verifying a backup.
Both report the post-drop smoke version, running executable SHA-256 and
missing smoke cases. New and resumed drops run the current binary's smoke
in a disposable workspace before editing the transition journal.

The plan accepts a backup bundle containing a checksummed manifest and a
raw or zstd SQLite payload. It matches the manifest's source workspace
directory to the supplied workspace, verifies file and payload hashes, runs
`PRAGMA integrity_check`, and compares the manifest with its payload. It
rejects a nonempty SQLite WAL or rollback journal. It then matches a
deterministic digest of schema definitions and stored rows, including both
migration ledgers and the authorization epoch, to one consistent workspace
snapshot. The SQLite schema cookie inside the backup is verified against
its manifest. The live comparison uses the migration ledger and schema
definitions because SQLite online backup can rewrite the cookie.
By default it verifies the newest local bundle under `backups/`
alongside a hosted-style `workspace/` directory or under a standalone
workspace. Supply `--backup` to use a specific bundle. The default age limit
is 24 hours. A rejected newest bundle remains a blocker.

For a compressed bundle, verification first counts the decoded SQLite bytes
without writing them. The scratch volume must have room for the decoded
database plus 8 GiB. Set `ANX_BACKUP_VERIFY_TMPDIR` to an existing directory
on a large volume for `pin-recovery`, `plan`, `prepare` or `drop`. The default
is the operating system's temp directory. Use private scratch outside the
workspace and its backup bundles. Verification removes the decoded copy when
it finishes or handles an interrupt. After a hard kill, the next compressed
verification using that scratch directory removes the abandoned copy before
checking available space.

## Qualify a disposable copy

1. Stop workspace writers and take a verified backup before any Phase 2
   schema is installed. Put a copy of the verified bundle under
   `recovery/pre-168` at the deployment root for a hosted `workspace/`, or
   under the workspace root for standalone operation. Keep the original.
   While writers are stopped, run the new binary's offline pin action against
   this same copy before opening it with a Release B build. Release B installs
   independent-index tables during startup, separately from migration 168.

   ```sh
   anx-core storage-maintenance drop-legacy-access-index pin-recovery --workspace "$ANX_WORKSPACE_ROOT"
   ```

   The command verifies the bundle at the fixed path and compares all SQLite
   schema and rows with the stopped workspace. It stores the matching hashes
   in that database. Keep writers stopped until upgrading the copy. Serving
   startup requires this record before applying migration 168 to an existing
   workspace in any compression mode. A rolling or offsite backup alone cannot
   satisfy the gate. A newly created, empty workspace can bootstrap directly.
   Plan, prepare and new or resumed drop verify the historical bundle against
   the pinned hashes. If a previous draft already upgraded a copy without a
   pin, start qualification again from a retained source that predates both
   the Release B independent index and Phase 2 storage. Keep the separate
   current backup for each cutover step.

2. Complete the Release A scan and provenance phases. Use `compare` and
   exercise ownership, selectors, streams and purge on the copy.
3. Stop core and all other workspace writers. Run `verify-parity --workspace
"$ANX_WORKSPACE_ROOT"` while the mode is `compare`. It builds the independent
   projection on a temporary SQLite online backup and records an epoch-bound
   proof. Take a current SQLite online backup after the proof is recorded.
   Use that bundle with `prepare --workspace "$ANX_WORKSPACE_ROOT" --backup
"$ANX_VERIFIED_BACKUP"`. Prepare allows no content changes since this backup.
   It rechecks the proof and compares the backup under the same write
   transaction that changes the projection. Restart the draft build on the
   copy to drain the independent scan.
4. Stop core and run `verify-parity --workspace "$ANX_WORKSPACE_ROOT"`
   again. This checks the finished independent projection while mode remains
   `compare`. The
   [copied-workspace parity matrix](../core/docs/specs/private-access-index.md)
   separately checks row visibility against the released reader.
5. The draft holds independent workspaces in compare mode. The eventual
   `drop` gate requires **on**, complete roots, closure, scans and provenance,
   and parity at the current authorization epoch for roots, ledger-2 owners
   and selector spellings. Promotion changes the epoch, so certify again in
   `on`. Purge still blocks the consumer smoke until a proof covers protected
   descendants of public targets the sparse graph never reached. Take a
   second matching online backup after certification and use it within the
   configured maximum age.
6. The retirement job holds the serving lease throughout. Stop all other
   workspace writers, including older binaries that lack the lease.
   The first commit records the scope ledger marker 170 and the current
   backup evidence in `ra_private_cutover_evidence`, including backup ID,
   creation time, and the manifest, payload and schema-and-row SHA-256 hashes.
   `ra_private_retirement` retains the path and hashes used for resume. The
   job records one removal per transaction in `ra_private_retirement_steps`,
   triggers first and tables second. Large tables drain in 512-row commits
   before their final drop.
   Keep the workspace stopped during any interruption.
   Repeating the explicit `drop` action checks the consumer gate again. If
   it passes, the command reopens the recorded bundle and verifies its
   checksums, SQLite integrity and the backup ID and manifest, payload and
   schema-and-row hashes. Keep the bundle at its recorded path. Journals from
   earlier drafts can use an explicit `--backup` path with matching evidence.
   Finish workspace migration 150 before starting retirement if its temporary
   fence is present. Older binaries report an
   unsupported scope migration or guarded ledger view. Use the newer
   maintenance binary to resume, or restore the verified pre-drop backup
   into a new directory. This build also refuses to serve a retired fixture.
7. Drop checks the current SQLite catalog before reclaim and again before
   reporting completion. A dependency or object installed after the first
   commit blocks completion. Reclaim uses up to sixteen 512-page ticks per invocation with a one-second
   budget per tick, passive WAL checkpointing between ticks and one truncating
   checkpoint at completion. Repeat the action while `complete` is false.
   With an existing non-incremental database the job reports available
   freelist bytes and skips physical reclaim. The report gives database bytes
   before and after, along with the core user table bytes and their share of
   allocated pages. The `reclaim_steps` field counts vacuum ticks in that
   invocation. Recovery point files and records are preserved.

## Per-workspace checklist

The post-drop storage maintenance smoke exercises offline compaction and the
three retired cursor jobs. The startup smoke confirms that this draft rejects
a completed retired workspace. Thirteen required runtime smoke cases still
need coverage. Complete consumer migration and runtime qualification before
authorizing a future cutover.

| Workspace | Pre-168 recovery verified with rollback reader | Preparation parity | Backup and prepare                                                     | Copy parity                                        | On and current-epoch parity                                   | Drop                                     | Reclaim          |
| --------- | ---------------------------------------------- | ------------------ | ---------------------------------------------------------------------- | -------------------------------------------------- | ------------------------------------------------------------- | ---------------------------------------- | ---------------- |
| anx       | [ ]                                            | [ ]                | [ ]                                                                    | Round 4 bounded scan sample                        | Blocked                                                       | Blocked                                  | Blocked          |
| personal  | [ ]                                            | [ ]                | [ ]                                                                    | Full qualification pending                         | Blocked                                                       | Blocked                                  | Blocked          |
| omi       | [ ]                                            | [ ]                | [ ]                                                                    | Full qualification pending                         | Blocked                                                       | Blocked                                  | Blocked          |
| zhc       | Workspace rollback-point exercise pending      | Passed on copy     | Historical round 3 result. Requalification with `pin-recovery` pending | 112,457 matrix decisions matched on a round 5 copy | Compare certified on copy. On certified in retirement fixture | Production gate closed. Fixture complete | Fixture complete |

The checks concern future workspace deployment. A copied snapshot's matrix
result does not certify the live workspace or its current authorization epoch.
Record the pre-168 recovery point and separately record the current backup ID
and hashes, accepted plan, and before/after database bytes for each authorized
cutover. Verify that each workspace's historical reader opens a fresh restore
of its pre-168 backup.

## Qualify a large read-only snapshot

From the repository root, start one bounded job per workspace.

```sh
ANX_PRIVATE_ACCESS_PARITY_TIME_LIMIT=30m scripts/private-access-parity-large.sh omi
```

The script also accepts `anx` and `personal`. It opens the selected
checkpointed snapshot in `/tmp/anx-shadow` read-only, reserves its own
scratch directory, and builds the local binary offline. The runtime limit
covers qualification. The default state directory is
`/tmp/anx-private-parity-$UID/<workspace>`. Set
`ANX_PRIVATE_ACCESS_PARITY_STATE_DIR` to choose a different private state
root. Read `progress.jsonl` while it runs and `result.json` when it succeeds.
Repeat the same invocation after a timeout or interruption. A handled
`SIGTERM` commits the active scan batch and emits `"phase":"paused"`. The
copy byte position, migration ledgers, provenance cursor, independent scan
cursor and comparison key survive between runs. The completed job removes
its scratch database and keeps the reports. A different source needs a
fresh state root.

The scratch workspace uses one SQLite connection and disables the serving
WAL watchdog. Scan batches wait up to 50 ms for a writer reservation and
adapt from 200 rows toward a 250 ms target, with a 2,048-row ceiling and no
yield between commits. A large individual input can exceed the target.

The final comparison checks all root, owner and selector facts in index
order, with at most 1,024 distinct keys per side per page. It compares each
key's multiplicity before advancing and restarts old comparison cursors once.
Equal owner
labels imply equal owner-based point decisions for every scope, so the
comparison avoids an actor-by-source Cartesian product. `evaluated` counts
the compared facts. `decisions` estimates the physical source rows times
the number of stored actor IDs plus anonymous. Composite row visibility
and recipient checks remain covered by the separate copied-workspace parity matrix.

### Round 4 scan sample

On disposable copies of the stalled anx scratch database, each measurement
averaged three 128-row batches. The retained pass counts source groups.

| Input               |   Before |  After | SQLite VM steps per batch, before → after |
| ------------------- | -------: | -----: | ----------------------------------------: |
| Events              |   206 ms | 191 ms |                         136,665 → 208,450 |
| Card revisions      | 7,631 ms | 123 ms |                       2,823,174 → 130,874 |
| Artifacts           | 1,004 ms | 447 ms |                         709,630 → 747,081 |
| Work evidence index | 2,412 ms | 118 ms |                       1,753,263 → 113,433 |
| Ref edges           |   183 ms | 1.8 ms |                          174,312 → 19,051 |
| Retained sources    | 1,006 ms | 111 ms |                          779,144 → 32,732 |

The old ref-edge plan scanned the source-type index between pages and
re-extracted the same source's fields through repeated edges. The new plan
seeks a rowid range and probes each edge's target spelling. A matched source
seeks its navigation edges by restricted target using the covering index,
so it can have many public outgoing edges with the same scan budget. The old
CPU profile spent about 68% of sampled CPU in regular expression matching.
Spelling probes already used their indexes.

The anx copy had about 28,000 source rows and 960 retained groups per pass.
Extrapolating from the sampled input rates gives roughly 15–30 seconds per
pass and approximately one to two minutes for a small number of passes.
For larger copies, 100,000 comparable payload-heavy rows take about 780
128-row batches, or roughly 1.5–6 minutes per pass. These estimates cover
the independent scan. Copying, provenance, payload sizes and further passes
can change total runtime.

A real SIGTERM paused the zhc copy command successfully. The resumed command
matched 63 root, owner and selector facts and reported 21,700 nominal
decisions. The checkpointed source copy kept its original checksum.

## Recover after a completed drop

Stop core and keep the post-drop database and all recovery points. Verify and
restore the pre-drop bundle into a new workspace directory. Start with a
decoder-capable binary and confirm authorization parity before redirecting
traffic. A backup includes committed writes and idempotency receipts up to its
SQLite snapshot. Retrying a write covered by the backup returns its saved
receipt. A later write must be resubmitted from a retained request with the
original idempotency key, and current access and concurrency checks still
apply. This backup contains no later write log or later receipt, so recovery
cannot reconstruct a later write whose request or applicable content is lost.

`TestPrivateAccessRestoreAfterFixtureDropAndReplay` exercises a full fixture
drop, restore, integrity check, access decisions, replay of a committed
pre-backup write, and resubmission and replay of a post-backup write.

`TestPrivateAccessPre168RecoveryOpensWithHistoricalReader` builds the
`v0.13.86` SQLite reader from the local Git history in the default short and
CI runs. It pins the historical bundle, upgrades the workspace copy and
re-verifies the bundle using that workspace's evidence. It then restores the
SQLite payload byte for byte into a fresh directory and opens it with the
historical reader to read a manifest and its inherited owner. The fixture
qualifies SQLite recovery. Artifact blob content remains unqualified.
Round 5 ran it with the readers from `v0.13.86` (`23e2803c`) and the
Phase 1 decoder commit `7015f128`. The copied zhc matrix and the historical
restore fixture certify different recovery inputs.

### Round 3 copy qualification

An SQLite online backup of the read-only zhc snapshot at migration 157 began
at 15,085,568 bytes. The regular binary completed `status`, preflight
`verify-parity`, `plan` with a verified backup, `prepare`, the independent
scan, and a second `verify-parity` in compare mode. Its `drop` command refused
while the serving and startup gate was closed. The source and the other
workspace snapshots were outside the write paths used for this run.

A separate zhc-derived fixture simulated clearing the serving-dependency
gate. After changing the fixture to on, the regular CLI verified current-epoch
parity and accepted its new backup in `plan`. A test transaction used the
production journal initializer under the same snapshot/backup checks as the
command. The real CLI then resumed the journal and removed 26 derived tables,
one view and 464 dependent triggers in one invocation. Four 512-page-budget
vacuum ticks completed in that invocation. Drop plus reclaim took 1.03 seconds,
measured after the test transaction committed.

| Fixture measurement      | Before drop | After reclaim |
| ------------------------ | ----------: | ------------: |
| SQLite file bytes        |  15,085,568 |     7,811,072 |
| Freelist bytes           |     524,288 |             0 |
| User table B-tree bytes  |     479,232 |       479,232 |
| Share of allocated pages |       3.18% |         6.14% |

The three roots, 15 closure labels and 45 selector spellings had identical
ordered digests before and after removal. The offline matrix also compared
the post-drop independent projection against the pre-drop legacy index with
zero mismatches across the same 112,457 decisions. SQLite `integrity_check` returned
`ok` on the dropped fixture. SHA-256 checksums for all 11 files across the
three recovery bundles matched before and after, including the pre-drop
SQLite payload `0b52f0fb50909e1280d5cc157eea44a753d14e07483c2347aa0856f7a322f128`.
Recovery inventories also matched after restore. An earlier read-only
diagnostic created transient sidecars beside disposable backup copies. The
sidecars were removed after verifying their WALs were empty and that all
original files still matched. Archive checks in the repeated run used
immutable reads.
The dropped fixture validates retirement and allocator behavior. Its serving
dependencies are tracked in the audit.

The offline compactor also accepted the completed retirement with
`--require-stable-access` and verified a separate 7,548,928-byte output. The
7,811,072-byte reclaimed source remained in place. This was a separate
qualification of the offline format check.

The hosted restore script copied the verified pre-drop payload byte for byte
into a fresh directory. It passed `integrity_check` and the new binary opened
the workspace. `TestPrivateAccessRestoredSnapshotMatrix` evaluated the backup
and restored copies with 1,051 rows, 112,457 nominal decisions, 9,459 directly
evaluated decisions and zero mismatches on each. The locally built v0.13.90
binary refused both pre-drop and restored copies with the same unsupported
private journal 169 error and left both database files byte-for-byte unchanged.
The separately kept pre-preparation recovery point is needed to roll back to
that binary. The zhc source contained only SQLite, so this experiment covers
SQLite-backed authorization and replay, with actual artifact blob restoration
outside its scope.
