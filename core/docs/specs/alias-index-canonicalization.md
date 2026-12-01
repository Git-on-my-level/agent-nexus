# Canonicalizing source aliases in the event access index

## Scope

The workspace storage audit found that the derived access index occupies
83–89% of the large workspace databases. Between 35% and 52% of raw edges
match alias spellings. A card update can copy 231 source entries and nearly
392 KB into one event. Current metadata, observations and the evidence
projection already publish many of those spellings. The audit's alias
counts are an upper bound on savings.

Keep event payloads and public contracts intact. Each source entry still
contributes the ordinary atoms for its authority, connection ID, native ID,
identifier and URL, along with every other non-alias field. The event ledger
deduplicates those atoms across the event as before.

## Why an identity substitution alone is unsafe

An alias is a publisher-declared spelling. There is no global uniqueness
constraint on it, and the evidence index can change when cards are updated,
folded or purged. Even a spelling deterministically derived from one
provider's ID can be another card's published alias, another resource's
literal ID, or a tombstoned spelling. An event can predate any of these
matches. The existing graph can deny the event because of a private parent
unrelated to the publishing card. In particular, a shared external key
denies references to the key, while merely publishing it does not confer
ownership on the other publishers. Linking all history through current card
metadata would change that distinction.

The first implementation uses immutable groups of exact aliases, keyed by
the canonical source tuple and sorted, deduplicated spelling set. The
publisher proves what can be moved. Existing exact matching still determines
which resources own each spelling. Groups are shared across event snapshots,
and each participating event gets a structural dependency on its groups.
This provides a workspace-local alias dictionary with historical semantics.
A later event can share a group after proving its publication independently.

Only short, ordinary strings with one exact legacy atom qualify. Preserve
typed or embedded references, prose candidates, encoded JSON, ambiguous
legacy values and URLs that might be internal. The first implementation
keeps every HTTP(S) spelling. Require the
identical spelling on a `source_refs` entry with the same complete tuple
published by the same card. The extractor recognizes top-level and patch
source refs in the event payload of the stored envelope, plus the flat
legacy shape. Unknown shapes and unverified publishers keep their original
atoms. Groups require at least two eligible spellings. Keep an atom on the
event if another field contributes it, including references, trash reason,
extensions or a
nonqualifying alias occurrence. A failed proof leaves the old representation.

## Authorization

For each moved spelling A, the old exact path from every matching parent P
to event E is replaced by P → group → E. The group has no independent
authority or navigable identity. It uses a reserved filter-prefixed kind
that existing candidate/identity rules exclude. Only exact atom matching can
reach it, and only its event memberships carry that denial onward. An
unrelated publication therefore keeps its old behavior and can still
restrict E through A. Current and future matching keys, owner changes,
purges and tombstones follow the same rules. Removing the publisher
afterward leaves the historical membership and spelling intact.

| Reader                                 | Effect of the representation change                                                                                                                                                                                                                                                                                                                                                                                          |
| -------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Admission keys and owners              | `storage/access_admission.go` matches compact atom digests to native/derived and published keys in both insertion orders. The group remains an ordinary exact-edge source and observes the same publication exclusions as an event. Membership inserts/deletes maintain a ledger-0 admission link. Graph, reachability and owner triggers propagate through it. Register no new spelling for the group ID.                   |
| Canonical graph and scoped event reads | `primitives/access_graph.go` and `resourceaccess/exact_edges.go` still probe compact target digests. The canonical walk follows group-to-event memberships using ledger-0 links under the existing indexed graph parent lookup. Point event loads, event ref batches, and bounded stream pages use that visibility or the equivalent materialized admission state. The existing event ancestry and payload read still apply. |
| Mentions and candidate guards          | `storage/access_mentions.go` resolves candidate text/identity pairs, including identities inserted later. Preserve all event atoms the mention matcher could use. Candidate validation in `primitives/access_admission.go` and `access_exact_values.go` still parses original request bytes and checks the existing spelling/owner indexes. Group IDs never become spellings.                                                |
| Receipt checks and historical wakeups  | `primitives/receipt_stream.go` reads direct exact/mention edges for wakeup rows, and the receipt triggers invalidate when a wakeup becomes referenced. Wakeup sources stay unchanged. Event-to-wakeup ancestry still starts from the same denied event. Keep wakeup-looking aliases and let the original exact matches and historical keys handle ambiguous bare IDs.                                                        |
| Tombstones and future identities       | Existing tombstones and historical wakeup keys retain former ownership. Exact keys inserted after an event also see the group atoms through the same digest index. The group remains independent of mutation or removal of its original card/evidence publisher.                                                                                                                                                             |

Accepted fast-path scope is indexed seeks by group and existing digest keys.
A point check uses the existing admission-owner lookup. The canonical
fallback adds work proportional to distinct matched groups and their event
memberships, with no scan of unrelated events, publishers or JSON. Track
fan-out under private roots when estimating write or fallback costs.

## Migration 164 and rollback

Schema migration 164 follows the ledger-1 retirement in migration 163.
Install group/membership schema, graph maintenance and the serving writer
atomically. Record the historical event high-water mark in that transaction.
An event created afterward gets the new representation in its normal write
transaction. Older writers must be stopped before activation. The new
projection and graph reader ship together.

Follow the migration 163 maintenance pattern. Visit a bounded event keyset
page per writer transaction. Build and attach a group's complete exact
edges first, then remove only the corresponding proved, redundant direct
edges. Update the durable watermark in the same commit. Before a page
commits readers use the old edges; after it commits they see the replacement
and the same dependencies. A failed or interrupted page rolls back.
This per-event fence is the readiness condition. Serving can continue
during the rebuild because each committed representation is complete.
The batch processes up to eight event IDs. A historical group is skipped
if any original compact edge is missing or an existing historical wakeup
key could have incomplete legacy contributions. Report bounded progress
without logging payloads or spellings.

For rollback, use a follow-up migration or maintenance mode on a binary
that still understands the shared representation. Disable the backfill and
restore the legacy writer while retaining membership cleanup for lifecycle
updates and deletes. In bounded pages,
copy each group's stored target atoms back to its member events and verify
that their compact keys are present before removing the memberships in the
same transaction. Keep the group-aware reader active until there are zero
memberships. Only then drop the shared schema, remove migration 164 from
the ledger and update the existing scope-ledger digest where applicable.
On an ordinary workspace, the pre-164 loader accepts the unknown migration
version. Its denial walk can reach a shared group through the compact ledger,
then stop at the group. **Rolling back the binary before restoring direct
event edges can expose member events to unauthorized readers.** The existing
scope-ledger fence rejects unknown versions on workspaces that already use it.

Replaying migration 116 rebuilds `event_alias` admission links from stored
memberships. The raw and compact alias group edges survive that rebuild.

Measure on a disposable copy with the same starting migration state.
Record page count, freelist, page size, and `dbstat` bytes for the access
tables and their indexes. Record event-edge and group/membership counts
and elapsed time, with backfill throughput and writer transaction times
for representative chunk sizes. Estimate savings from removed per-event
edges and related compact/admission rows minus shared graph and membership
storage. Inspect the spread of reuse and eligible spellings across event
shapes. Page count describes allocated space, while freelist and live
B-tree bytes show space available for reuse. Run the opt-in measurement
from the repository root with a disposable SQLite copy:

```sh
cd core
ANX_ALIAS_INDEX_COPY=/tmp/anx-alias-copies/anx.sqlite GOPROXY=off timeout 900s \
  go test ./internal/storage -run '^TestMeasureEventAliasIndex$' -count=1 -v -timeout 13m
```

The helper modifies the copy in place. For audit copies older than migration
163, it applies prerequisite schema changes before the baseline and leaves the
independent ledger-1 cleanup job idle throughout both measurements.

A trial on a 3,338-event copy took 2m6s for migration 164 and 418 rebuild
batches. The longest batch took 2.08s. It produced 245 shared groups and
25,465 group memberships.

| Metric                         |        Before |         After |
| ------------------------------ | ------------: | ------------: |
| Direct event edges             |       393,847 |       317,452 |
| Access B-tree bytes            | 1,133,887,488 | 1,059,627,008 |
| Allocated pages at 4,096 bytes |       311,953 |       312,659 |
| Free pages at 4,096 bytes      |             0 |        18,832 |

### Open review findings

- Finding 4 covers write cost. An event write extracts candidate groups and
  subtracts shared atoms from the full reference set. Replacing memberships can
  repeat reachability maintenance even when an event keeps the same groups.
- Finding 8 covers backfill progress. A page that consistently exceeds the
  10-second maintenance deadline rolls back each time. The cursor stays on the
  same page while the existing event edges serve reads.

## Later source manifests

Intern immutable source entries by canonical tuple and content hash. A
manifest records the ordered entry versions and can reuse them across
card metadata and event snapshots. Store bounded deltas between
keyframes on repeated updates. Hydrate the same historical bytes/values
and ordering for callers. Attach each event to the exact dependencies
of the entry versions it used. Evict an entry version only after all
uses are gone. Apply the same crash-safe cutover discipline to backfill
and access verification. Migration 164 leaves the event payload format
intact.
