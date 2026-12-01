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
projected to distinct restriction labels. `ra_private_spellings` stores
matchable atoms, navigation names, prose targets, published keys and
read-time selector spellings only for reached vertices.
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

For normal writes, run the existing Go extractor on the changed source and
match against current private spellings in the same transaction. A newly
reached source publishes its spellings and can extend the closure. The work
queue visits each new vertex or owner membership at most once per generation.
Keep enough match provenance to retract one contribution independently; when
edges or roots disappear, recompute affected reachability from surviving
roots so cycles cannot sustain themselves. The offline builder computes a static fixed point. Release A uses the live
legacy extractor and admission writer as its transactional input.

When a root, ownership input, private alias, identity or tombstone can add
matches to previously written rows, create a durable pending scan record in
the same transaction. It records the generation, pending targets/spellings,
source cursor and a source-write watermark. Process keyset chunks with the
cursor and matches committed together. Concurrent source writes match both
active and pending generations or enter a durable change log. New transitive
spellings enqueue subsequent rounds.

Reads keep the same public entry points. Point and batch candidates seek
closure membership, and typed and arbitrary-text guards seek shadow
spellings. While scanning, check an unverified source's payload, current
parents and typed references against pending spellings in the same snapshot.
A direct hit can deny immediately. A direct miss needs further proof because
an unscanned intermediate reference may become restricted and introduce a
new spelling. Already-scanned rows can also need another round. Release A treats all scoped resource rows as unproven while a generation is
pending in `on` mode. Apply the fence in the consuming statement before
pagination, aggregation and payload loads, including stream pages. The worker
clears it in the same transaction that observes completion and an empty change
log. A later writer raises the fence again in its own transaction.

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

Migration `privateAccessReleaseAVersion` is 164. It records its state in
`ra_private_migration`, outside the authority ledger. A pre-release loader
with a fenced authority ledger rejects unknown versions there. Startup
installs only new objects and leaves each existing table, view and trigger
definition intact. The compatibility test reopens the migrated database
through the pre-release loader and exercises legacy writes. Reconcile the
164 reservation with #594, #596 and AN-28 at merge. If #596 lands first,
adapt the provenance reader to its stored-atom decoder before combining the
releases.

The background migration copies historical provenance in keyset pages before
the serving build can clear its fence. Each page commits its cursor and data
together. New triggers preserve series and revision contributors as canonical
rows disappear. Legacy edge deletion retracts retained contributions.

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

The default `off` mode serves legacy decisions. `compare` serves legacy
decisions while counting differences from private predicates whenever the
private index is ready. Core emits aggregate counts at one-minute intervals
and at shutdown. `on` selects private ownership labels and selector
spellings, subject to the pending fence. Recipient rules and the historical
unknown-series marker still apply.

Set the workspace mode from the host that owns its SQLite database.

```sh
sqlite3 -cmd '.timeout 5000' "$ANX_WORKSPACE_ROOT/state.sqlite"   "UPDATE ra_private_control SET mode='compare' WHERE singleton=1;"
```

The same statement accepts `on` or `off`. The setting and authorization
epoch change in one transaction. Use the following status query to check
readiness. The generation advances when a new fence is raised.

```sql
SELECT mode, generation, EXISTS(SELECT 1 FROM ra_private_pending_scan) AS pending
FROM ra_private_control WHERE singleton=1;
```

Roll back to the legacy reader by setting `off`. A binary downgrade can keep
using the same database. The additive triggers continue to collect changes
while it runs, and Release A resumes the pending work when it returns.

Point decisions seek up to three owner ranges by `(kind,id)`. Selector
decisions seek exact or prose keys for the candidate's atoms and confirm prose
boundaries before applying owner ranges. Each statement reads singleton mode
and fence state. Event and receipt payload reads keep their existing page
bounds. Board preview filtering applies before the cap in `on` mode. Board
rollups seek relevant placements by denied card ID. Compare mode performs
both predicates for eligible reads. Workspace-scoped reports that request the
complete denial set can still materialize the restricted closure.

## Release B

Replace the legacy extractor and admission-output feed with an independent
private-side writer. Verify read, write, scan and retraction parity with
production shadow comparison and the offline matrix before retiring legacy
consumers. Audit receipt snapshots, reference lookups, projections and purge
before removing their legacy indexes.

Then remove the old readers and triggers, drop unused tables, and reclaim
pages through the bounded incremental vacuum introduced by #595
(`core/internal/storage/incremental_vacuum.go`). Release B is forward-only.
Recovery after the drop requires a compatible backup and write replay or a
verified rebuild of the legacy index. Preserve the retained history
throughout that transition.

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
