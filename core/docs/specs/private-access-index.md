# Restriction-scoped access index

This is an offline prototype. The shipped read paths, writers, schema and
maintenance jobs keep using the existing access indexes. A live cutover requires
a separate migration and a decision-equivalence gate.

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
aggregating or returning rows. The main graph inputs are:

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
past access inputs. Compacted series contributor states, removed document
revision contributors and historical stale projections are examples. Preserve
or recover this provenance before a live cutover.

For normal writes, run the existing Go extractor on the changed source and
match against current private spellings in the same transaction. A newly
reached source publishes its spellings and can extend the closure. The work
queue visits each new vertex or owner membership at most once per generation.
Keep enough match provenance to retract one contribution independently; when
edges or roots disappear, recompute affected reachability from surviving
roots so cycles cannot sustain themselves. The prototype builds a static
fixed point and does not install these writers.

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
A direct hit can deny immediately. A direct miss alone cannot grant access:
an unscanned intermediate reference may become restricted and introduce a
new spelling. Already-scanned rows can also need another round. Retain the
old exact policy as the read fence during migration. After retiring it,
require proof that outgoing ancestry and applicable spellings are complete
for the pending generation before granting access, or temporarily deny the
unproven row. Keep this fence before pagination, aggregation and payload
loads, including stream pages. Clear it atomically once closure reaches a
fixed point and the change log drains at the same watermark. This can
temporarily hide rows after retirement and needs explicit product approval
and latency testing before shipping.

## Equivalence boundary

The matrix compares visibility of stored rows through the existing scoped
relation entry points, including private projections and recipient-scoped
rows. This measures authorization independently of lifecycle filters and
route-specific roles, tokens, resource existence or stream cursor behavior.
The canonical and indexed policies can differ on legacy state. Such a
difference must be investigated before either can be retired.

`AccessScope` distinguishes the actor by root-owner equality and for direct
recipient rows such as attention placements and dashboard pins. Exercise
each distinct workspace actor ID, including agent actor IDs, retained text
owners and recipient IDs, plus anonymous and a synthetic unrelated actor.
Agent IDs and usernames that resolve to the same actor have the same row
authority. Auth-admin status bypasses the placement recipient test while
preserving ordinary ownership checks. Exercise both admin states. A nonempty
actor equal to `PMActorID` ignores conditional roots in the internal scope
API while still checking unconditional roots and recipient rules. HTTP
authentication does not populate that field. All unequal PM selections are
equivalent. Also exercise the trusted no-scope context. Synthetic combinations
exercise the policy boundary even when no current credential can select them.

## Migration and rollback

1. Install the shadow schema additively. Seed declarations, scan in bounded
   chunks, preserve non-reconstructible historical provenance, and replay
   concurrent changes with the old policy authoritative.
2. Verify both models in-process at the same authority epoch. Require exact
   parity on the full offline matrix and on live served decisions before
   cutover. Verify bounded read behavior, stream epochs and the pending fence
   separately. Switch the active index, completed watermark and reader epoch
   in one transaction.
3. Keep dual writes and the old readers/tables through the rollback window.
   Rollback during this window is a transactional reader switch. After
   stopping the old writers or dropping their tables, the migration is
   forward-only for the running database. Recovery then needs a compatible
   backup plus a write replay strategy or a verified rebuild of the old
   index, which may take hours. Retained historical provenance must survive
   either route.
4. Remove old readers and triggers before dropping unused tables in a later
   release. Audit non-admission consumers, including receipt snapshots,
   reference lookups, projections and purge. Reclaim free pages through the
   bounded incremental vacuum introduced by #595
   (`core/internal/storage/incremental_vacuum.go`).
