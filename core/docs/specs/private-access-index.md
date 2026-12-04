# Restriction-scoped access index

Release A adds a private-side serving index and keeps the legacy access index
operational. The workspace defaults to the legacy reader. The independent
offline builder remains the decision-equivalence oracle.

## Current decisions

A root is a thread with a nonempty `body_json.pm_actor_id`, a retained purge
tombstone, or an artifact with a NULL content reference manifest. Threads and
tombstones contribute their owner. An unknown artifact contributes an
unconditional denial, including for the owner or an auth admin. The owner value
has no SQLite affinity in the owner index. A legacy numeric JSON owner does
not grant access to an actor with the corresponding text ID.

For each root, walk from a target to every source that inherits its
restriction. Carry the root's entire restriction along every path. A resource
is denied if any reached root is unconditional or belongs to a different
actor. Two different owners on the same resource can deny both. An absent
scope is trusted internal access. An empty actor in an installed scope is
anonymous. Ordinary admin scope still inherits resource denial.

The existing GET path uses the selected ledger in
`resource_access_admission_owners`. The scope without GET candidate admission
can walk indexed graph inputs directly. The released compact ledger hashes
exact atoms using SQLite's ASCII case fold. Structural and prose edges are
independent of that ledger. Both paths enforce visibility before limiting,
aggregating or returning rows. The main graph inputs follow.

- Structural links in `resourceaccess.StructuralOwnershipEdges` include backing
  threads, board-to-card, parent threads, events, artifacts, document and card
  revisions and their artifacts, inbox parents, wakeup threads and trigger
  events, plans and work projections. Several links are reciprocal, so cycles
  are valid. A restricted message contributor can restrict the document whose
  backing thread it shares. `document_history` is a virtual vertex for the
  published union of revision and revision-artifact dependencies, including
  history retained after a revision was removed.
- Each `OwnershipSources` and filter field uses the existing Go extractor.
  Structured JSON contributes nested keys and strings. Scalar fields can also
  contribute their complete value, including legacy JSON-shaped IDs. The
  extractor includes typed refs, normalized handles, the document synonym and
  embedded URLs. Inbox parent scalars contribute both raw and typed atoms.
  Exact inheritance resolves bare vertex IDs (except plans), typed IDs,
  typed handles, virtual revision handles, retained aliases and tombstones.
  Navigational `ref_edges` with `edge_type='ref'` resolve typed endpoints
  case-insensitively, including legacy empty handles. A normalized work
  project ref links the card to its topic.
- Prose inheritance uses typed identities and the original tagged text
  candidate. Prefix buckets only select candidates. The complete
  `TextHasReference` test enforces the Unicode and Markdown boundary rules.
  Later identities, aliases and renames can deny text written before them;
  bare prose words alone do not resolve as identities.
- Evidence lookup keys publish `external_key` vertices owned through their
  cards. Native Nexus keys retain native resolution. External source URLs
  may resolve directly to a card even outside the bounded evidence lookup
  projection. Retained tombstone URLs and keys continue to resolve after
  purge. A publication in work metadata, observations or evidence does not
  import privacy from a different publisher of the same key. Explicit
  references in non-publication fields still inherit it, using the external
  extractor's field exclusions.
- Historical wakeup rows already have indexed canonical parents. The old
  ledger can walk those parents and introduce a reached wakeup's raw and
  typed spellings lazily. Receipt reads also check current wakeup ancestry
  and lifecycle in an epoch-validated page. Filter kinds inherit privacy on
  their rows without becoming navigable identities. PM rows share ACL by
  ID across their kinds, and series streams key inherited provenance by
  `(series,labels)`. The separate unknown-series marker survives compaction.
- Selector checks use their own spelling rules. A typed endpoint comparison
  is binary. Arbitrary JSON also checks folded bare atoms and typed prose.
  A graph key and a selector spelling therefore need separate match modes.
  Some scoped relations also check multiple vertices, recipient equality,
  or a referenced parent. Index membership alone is not the full row policy.

## Shadow model

`ra_private_roots(kind,id,unconditional,owner)` records declarations.
`ra_private_closure(kind,id,unconditional,owner)` stores their fixed point
projected to distinct restriction labels. Release A stores read-time selector
spellings for reached vertices in `ra_private_spellings`. The offline model
also materializes matchable atoms, navigation names, prose targets and
published keys in that relation.
`ra_private_matches(source_kind,source_id,target_kind,target_id)` records
only dependencies on a reached vertex, including structural edges used to
carry restrictions. The same spelling can resolve to several vertices.
Neither a spelling nor a matching edge grants access.

The offline build expands structural links from reached vertices and scans
source rows in keyset chunks against newly discovered spellings. It repeats
until no new vertex is found, then propagates root/owner labels over the
retained edges. It uses canonical privacy declarations, source fields,
current identities and publication data. Card revision keyframes/deltas can
recover the complete manifest when its verified pruned form is present.
The prototype must report mismatches where current data cannot reconstruct
past access inputs. Release A gives the builder retained atoms for compacted
series, removed revision contributors, stale projections, pruned manifests,
and surviving edges whose source row disappeared. It also preserves historical
wakeup spellings and tombstones.

An independent transactional writer can run the existing Go extractor on the
changed source and match against private spellings. Newly reached sources
publish their spellings and extend the closure. Deleting edges or roots
requires recomputing affected reachability from surviving roots so cycles
cannot sustain themselves.

A privacy change that can affect existing sources raises a durable pending
generation in the same transaction. The worker commits matches with each cursor
advance. Transitive changes and concurrent writes add targets to the change
log. The synchronous admission writer resolves structural parents, typed
references, aliases, atoms and prose, and carries restrictions through every
reached intermediate.

In `on` mode, an indexed miss in the selected admission closure proves a source
has no private dependency. For a reached source, the reader checks that its
owner labels have been seeded and seeks the source's change-log key. The
source stays hidden until its spelling stage finishes. Incoming edges already
contribute their owner labels in the synchronous writer, so a proven source
can follow the normal owner check while other scan jobs are pending.
Historical wakeups also check their canonical parents against the historical
scan cursor. Standalone JSON and endpoint selectors use bounded probes into
the synchronous spelling indexes while the private spellings are being built.
An unavailable proof or exhausted budget hides the candidate. The same
predicates run before pagination, aggregation and payload loads, including
stream pages.

## Equivalence boundary

The matrix uses `WithRequestAccessScope` through the same scoped repository read
handle as ordinary GETs. For each relation in `privateShadowRelations`, it
enumerates physical rows in keyset pages and compares scoped row presence
against the shadow. The list includes all ownership source and filter tables,
the PM store when present, work/evidence, inbox and series rows, and selected
policy-filtered projections. Search postings, audit roles, route-specific
guards, field redaction and stream cursor behavior are outside the row matrix.
The fixtures also exercise the canonical graph scope. A separate comparison
checks every selected-ledger closure label, including synthetic and non-live
vertices. Investigate any difference before retiring either policy.

`AccessScope` distinguishes the actor by root-owner equality and for direct
recipient rows such as attention placements and dashboard pins. Exercise
each distinct workspace actor ID, including agent actor IDs, retained text
owners on either side and recipient IDs, plus anonymous and a synthetic
unrelated actor. Agent IDs and usernames that resolve to the same actor have
the same row authority. Auth-admin status bypasses the placement recipient
test while preserving ordinary ownership checks. A nonempty actor equal to
`PMActorID` ignores conditional roots in the internal scope API while still
checking unconditional roots and recipient rules. HTTP authentication leaves
that field empty. All unequal PM selections are equivalent.

The harness expands both admin states and both applicable PM states, plus
the trusted no-scope context. Within each admin and PM state, two nonempty
actors share a representative when neither has a distinct comparison result
against an owner, placement recipient or dashboard pin. PM-self disregards
the owner comparison and auth-admin disregards placement recipients. Any
mismatch is emitted for every member. The report maps each enumerated scope
to the representative that ran. The ungrouped switch evaluates each scope
independently.

## Release A

Migration `privateAccessReleaseAVersion` is 166, the next free number at merge.
It is a journal version in `ra_private_migration`, not a `schema_migrations` row.
The earlier preview journal version 167 is still recognized, and reopening a
preview workspace preserves its version and progress so the previous Release A
build can still reopen it. Release A provenance reads through the stored-atom decoder, including packed
atoms written after migration 168.

Release A records its migration in `ra_private_migration`, outside the authority
ledger, so pre-release loaders can open the workspace. Startup installs new
objects and retains existing table, view and trigger definitions. The
compatibility test opens the migrated database through the pre-release loader
and exercises legacy writes. The cross-binary check also runs series
compaction, a daily-rollup delete, and document and artifact purges against
a migrated workspace with `on` saved. Copy
`core/internal/primitives/testdata/private_access_downgrade.go.txt` to
`main.go` in a command directory inside a pre-Release A core checkout. Build
that command and set
`ANX_PRIVATE_ACCESS_DOWNGRADE_BINARY` to that executable when running
`TestPrivateAccessDowngradeDeletesAndPurges`.

The background migration copies historical provenance in keyset pages.
The worker prioritizes root and closure seeding and the serving scan. It gives
the provenance copy a separate, lower-priority write transaction after every
eight scan batches and whenever the scan is idle. Each transaction commits its
data and cursor together. Scan slices start new transactions for up to 20 ms.
The worker reduces page sizes when transactions exceed that target. SQLite
commit activity or a busy writer reservation triggers a yield of at least
200 ms. Idle slices yield for 20 ms while work remains. Serving provenance
pages carry up to 16 edge rows (128 keys for other phases) and target 20 ms.
A large source can overrun a page while its atom keys are first built.
Phase zero pages by edge rowid, checks source existence once per distinct
source in the page, and checks rebuildable atoms against a source-local
set of keys. Each canonical contributor probe still selects up to eight
rows. The bounded in-memory cache reuses a source's keys when the contributor
bytes match in the next page's transaction. When no probe reconstructs an
atom, the copy retains the existing decoded body and stored spelling.
Wakeups and tombstones use integer-key range scans. Retention triggers
preserve series and revision contributors while
provenance is copying or restricted roots or labels exist. Once provenance
is complete, a workspace without restrictions skips atom extraction on
retention writes. The legacy writer still maintains historical aggregate
edges and their lifetimes. Legacy edge deletion retracts retained
contributions.

On a 24 GB workspace, the initial seed and serving scan depend on restricted
labels and their indexed dependencies. Each provenance page visits its bounded
edge, wakeup-key or tombstone range. Phase-zero extraction also depends on the
size of the canonical contributor fields and cache reuse across pages.
On-disk size alone cannot predict elapsed time. Throughput depends on row
mix, cache and writer traffic. Ownership parity can accumulate throughout
that copy once the roots and closure are seeded.

The live projection shares Release A's legacy Go extraction, reference
resolution, and root-reachability writer. Additive triggers copy selected
resolved membership changes into the private roots, closure and matches in the
same transaction. The legacy writer already handles transitive introduction
and recomputes affected reachability on retraction. The background job seeks
resolved edges and canonical identities for reached targets, builds selector
spellings, and drains changed targets before releasing the fence. Live
maintenance therefore requires the old admission writer and its indexes.
The independent offline builder uses canonical inputs and the retained
provenance to check the result.

The default `off` mode serves legacy decisions, including the original Go
candidate walk for selector validation. Scoped reads select released SQL
after a singleton mode lookup in the same SQLite snapshot. Pooled reads
hold that snapshot until their result cursor closes. `compare` serves legacy
decisions while counting ownership differences as soon as the closure seed
finishes. Selector and composite comparisons start when the scan drains. `on` serves private ownership labels and selector
spellings with the row-scoped pending fence. Recipient rules and the historical
unknown-series marker still apply.

Use `anx-core storage-maintenance access-index status` on the workspace host.
It prints JSON with the mode, the four readiness flags, the pending generation,
and scan and provenance progress. A finished scan reports null for the pending
generation and scan. While a scan is pending, status includes the build phase,
committed batch count, current target stage and whether its cursor has advanced.
The top-level `provenance_phase` remains available after the scan drains.

Compare counters are local to the serving core process. Core logs interval
totals every minute and at shutdown. The read-only `GET /auth/access/index`
endpoint and `anx access index status` also report the serving process's compare
decisions, mismatches by kind and latest mismatch time. Both require a human
bearer session with `access.admin`.

### Compare-first rollout

Changing index mode is a storage rollout operation for host operators.
Run the command on a host with filesystem access to the initialized workspace.
Pass the directory containing `state.sqlite` via `--workspace` or set
`ANX_WORKSPACE_ROOT`. The command works while core serves the workspace. Each
changed mode, authorization epoch increment and auth audit event
`private_access_index_mode_changed` commit together. The event records
`storage-maintenance` as its source.

Enable comparison once `ready.roots` and `ready.closure` are both true.

```sh
anx-core storage-maintenance access-index status --workspace "$ANX_WORKSPACE_ROOT"
anx-core storage-maintenance access-index set-mode compare --workspace "$ANX_WORKSPACE_ROOT"
```

Exercise representative reads while provenance is copying and confirm that
compare decisions increase with no unresolved mismatches. Include selector
reads after `ready.scan` becomes true. Use the offline equivalence matrix to
investigate differences. Selecting `on` remains a human product decision after
all four readiness flags are true and parity is established. If the requested
mode's readiness requirements are unmet, the command exits with an error.

```sh
anx-core storage-maintenance access-index set-mode on --workspace "$ANX_WORKSPACE_ROOT"
```

Operators can switch to `off` at any time with
`anx-core storage-maintenance access-index set-mode off --workspace "$ANX_WORKSPACE_ROOT"`.
A binary downgrade can keep using the same database. The additive triggers
collect changes while it runs, and Release A resumes the pending scan on
restart.

### Read costs

Point decisions seek by `(kind,id)` and inspect at most two distinct owner
labels for an ordinary actor. During a pending scan, reached candidates also
check the seed cursor and one indexed source key. Unrelated candidates miss
the selected membership index. Denial-set queries seek the unconditional
range and the owner ranges below and above the actor. After seeding, they
enumerate pending source keys only. Derived topic and board projections
probe their attached children by parent key. Selectors seek exact atom keys or prose candidates and
confirm prose boundaries before applying owner ranges. Pending selector probes
cap the input size and candidate counts. Each statement reads singleton mode
and fence state. Event and receipt payload reads keep their existing page
bounds. Board previews filter before the cap, and board rollups seek relevant
placements by the restricted card IDs. Workspace reports that request the
complete denial set can materialize the restricted closure. Status uses
singleton reads and a first-row seek on the pending target queue.

The 4,096-card scale gate in `on` mode passed all 54 request samples. The
largest sample used 34,808 SQLite VM steps against the 50,000-step ceiling.

## Release B (draft)

Phase 2 storage compression is bundled at ledger migration 168. Release A
uses 166 for its private journal and also recognizes the 167 preview. The
compression number leaves those slots available to reconcile stacked migrations.

The opt-in independent writer extracts atoms in canonical write triggers and
probes restricted spelling digests. Prose matches use a candidate bucket and
the complete boundary matcher. Matches and affected closure labels commit in
the source write transaction. Retractions recompute descendants from surviving
roots and incoming labels, so a disconnected cycle cannot keep its old owner.
A durable scan seeks canonical sources by key, repeats when a new restricted
identity appears, and reuses the Release A writer-yield budget. Targets leaving
the closure queue their incoming edges for bounded deletion. Activation records
private journal version 169 to keep the Release A worker from reopening an
independently maintained projection.

The draft serves released decisions in compare mode while it qualifies the
independent projection. The existing HTTP mode control refuses to switch an
independent workspace to `on` in this draft. Fixture tests drop the legacy
catalog from isolated databases and exercise transactional matching, scan
resumption, and settled receipt, revision, event alias and search reads.
Pending proofs, business write admission, purge, historical provenance and
normal post-drop serving still block the destructive operation.
The [legacy consumer audit](legacy-access-consumers.md) records 16 rows.
Four are migrated, ten are partial, one (purge and handle reservation) is
unfinished, and one is pre-drop only.

The parity command checks both directions for roots, closure labels and selector
spellings, then records the authorization epoch. Before preparation it qualifies
the independent writer on a SQLite online backup while the workspace remains
in compare mode. After preparation it can compare in compare or on mode.
The readiness flag expires on an authorization change or pending scan. The offline matrix separately checks
resource visibility for all enumerated principal scopes. Enable
`ANX_PRIVATE_ACCESS_INDEPENDENT=1` in the migrated-snapshot harness to evaluate the
independent projection against the legacy reader.

```bash
ANX_PRIVATE_ACCESS_MIGRATE_SOURCE=/tmp/anx-shadow/anx.sqlite \
  ANX_PRIVATE_ACCESS_INDEPENDENT=1 GOPROXY=off GOSUMDB=off \
  timeout 1200s go test ./internal/primitives -run '^TestPrivateAccessReleaseLegacySnapshot$' \
  -count=1 -v -timeout 19m
```

Run from `core/` and point the harness at a stationary, checkpointed copy.
The harness writes to a disposable migrated copy under `/tmp`. On zhc the
matrix matched all 112,457 decisions across 1,051 rows. Six-minute runs on
anx, personal and omi expired during migration or Release A provenance
preparation. Large-workspace independent scan and reclaim timings remain
unverified.

During a pending scan, the independent reader can derive a denial through
exact references between up to 16 events and a current private thread root.
Each event contributes at most 8 KiB of fields to that proof. The row-scoped
legacy owner seek covers paths the bounded proof cannot resolve. Pending
selector proofs retain their bounded candidate probes.
A denial-set consumer can enumerate the restricted legacy labels during a
pending scan. Status reads singleton rows. Plan traverses catalog B-trees
and reads the selected backup bundle as an explicit maintenance operation.

### Release order

Use **compare → preparation parity → current backup → prepare → drain →
post-prepare parity** to qualify a copy. The eventual retirement gate requires
**on → parity for the new epoch → a second current backup → drop → reclaim**.
This draft holds the independent workspace in compare mode pending the
[legacy consumer audit](legacy-access-consumers.md). The operator checklist
is in the [Release B runbook](../../../runbooks/private-access-release-b.md).

The pre-drop `plan` reports the current readiness and parity flags, remaining
blockers, verified backup ID and SHA-256 when available, candidate objects and
their B-tree sizes, database and freelist bytes, user-data share and
auto-vacuum mode. It verifies the bundle's manifest and integrity and compares
a deterministic schema and row digest to a live read snapshot. Preparation and
retirement require zero changes since the accepted current backup.
`ra_private_cutover_evidence` records the backup ID, creation time, manifest
SHA-256, decoded SQLite payload SHA-256 and deterministic schema-and-row
SHA-256 for each step. The audit event mirrors that evidence.
`ra_private_retirement` retains the current backup's path and hashes for resume.

Run `pin-recovery` before the workspace installs any Phase 2 schema.
Release B installs its independent-index schema during startup, separately
from migration 168. The command compares the
separate bundle under `recovery/pre-168` with the stopped workspace's SQLite
schema and rows in one transaction and records that proof in
`ra_private_cutover_evidence`. The bundle must pass checksum, integrity and
manifest validation. Both databases must have migration ledgers earlier than
168 and omit Phase 2 storage, the independent index and retirement schema. Plan, prepare and new or resumed drop verify
the bundle against the evidence stored in that workspace. A workspace
already upgraded without the evidence cannot establish it retroactively.
The historical recovery point can be older than the current-backup age
limit. The workspace lease and SQLite transaction protect the comparison
and evidence write.

The scope ledger records version 170 before removing any legacy object.
Migration 150 must finish before retirement can install its fence. Older fenced
loaders reject the unknown version and earlier loaders fail on the guarded
ledger view. The catalog supplies the derived `resource_access_*` tables and
views. The epoch, tombstones, unknown-series facts, canonical aliases and
recovery history are retained. `ra_private_retirement_steps` commits each
removal with its progress. Resume checks the current consumer gate and
verifies the current backup against its recorded hashes. Earlier journals
can add the missing manifest hash after matching their recorded payload and
snapshot hashes. The command requires an empty legacy catalog before
reclaim and before it reports completion, including objects added after the
journal recorded its steps. SQLite incremental vacuum uses the page and time budget from #595 and
checkpoints the WAL between steps. Remaining consumers keep the retirement and
post-drop startup gates closed.

The draft runtime consumer smoke builds a disposable workspace, retires the
catalog-derived objects through the production drop steps, validates the
completed ledger and attempts the normal workspace open. Its required cases
come from the consumer audit, and an absent case blocks retirement. Status
and plan report the smoke version and running executable SHA-256. A
successful smoke is required before the journal records that version and
hash. The startup smoke confirms the serving refusal. The other 14 required
runtime cases remain open. Focused fixture tests and copied-workspace parity
qualify the behavior they exercise. Retirement and post-drop serving remain
blocked pending runtime qualification.

Recovery restores the verified pre-drop backup into a fresh workspace.
Idempotency receipts committed before that recovery point accompany their
mutations. Later writes require retained requests and content for resubmission.
The backup and restore sequence and measurements from the zhc-derived
retirement fixture are in the [runbook](../../../runbooks/private-access-release-b.md).

## Running the offline oracle

From `core/`, run the opt-in test on a stationary, checkpointed SQLite copy.
The path and its resolved target must be under `/tmp`. Snapshots at migrations 157 and 163
were exercised. The main database opens with
`mode=ro&immutable=1`, so the harness can read a chmod 444 copy and leave its
journal and shared-memory files alone. It attaches a fresh writable
`shadow.sqlite` in the output directory printed by the test.

```bash
ANX_PRIVATE_ACCESS_SOURCE=/tmp/workspace-copy.sqlite GOPROXY=off GOSUMDB=off \
  timeout 1200s go test ./internal/primitives -run '^TestPrivateAccessShadow$' \
  -count=1 -v -timeout 19m
```

Change `ANX_PRIVATE_ACCESS_SOURCE` for a different snapshot. For a large copy,
use `timeout 3600s` and `-timeout 59m`. Set
`ANX_PRIVATE_ACCESS_UNGROUPED=1` to evaluate every enumerated scope directly.
For the fixture tests, leave the source variable unset and run
`timeout 120s go test ./internal/primitives -run '^TestPrivateAccessShadow(Rebuild|RejectsUnsafeSource)$' -count=1 -timeout 110s`.

The output directory under `/tmp` contains the shadow database and these
reports.

- `size.tsv` lists B-tree bytes by table including its indexes. The test logs
  total shadow bytes from page count and page size, and the old access
  B-tree total including retained access-owned provenance tables.
- `principals.tsv` maps scopes to their evaluated representatives.
- `counts.tsv` lists stored rows, decisions over all enumerated scopes,
  decisions directly evaluated, and mismatches per kind and in total.
- `mismatches.tsv` records every row decision difference with its principal.
  Boolean values indicate row visibility. Compound physical keys are JSON arrays.
- `closure-diff.tsv` records owner labels present on only one side.

The builder reads canonical source fields, durable tombstones,
Release A provenance and published evidence lookup keys. It builds without
the existing admission graph, raw edges, exact indexes, identities, mentions
or owner labels. The
unknown-series marker is a durable access input shared by both readers.
A missing historical contribution can change a matrix result. Even a clean
result only establishes parity for authorities, spellings and records in that
snapshot. Retain the historical input needed to prove future privacy changes.

Existing normalized references and structural edges allow indexed lookups in
production for reaching known private targets. A future point decision
seeks the closure by `(kind,id)` and examines that vertex's restriction labels.
The offline builder walks the small closure plus one read of the source
fields per spelling frontier. The matrix holds 512 row keys at a time and
streams counts and mismatches. Running time scales with payload bytes, the
number of spelling rounds, and the number of stored rows and scope classes.
Deep chains can require additional passes. Benchmark the larger snapshots
before relying on the one-hour target.

To exercise Release A on a pre-release snapshot, set
`ANX_PRIVATE_ACCESS_MIGRATE_SOURCE` to the checkpointed copy under `/tmp` and
run `TestPrivateAccessReleaseLegacySnapshot`. The test copies the file
before writing and compares the new closure to both the retained decisions
and the fixed point of the private roots and matches.
