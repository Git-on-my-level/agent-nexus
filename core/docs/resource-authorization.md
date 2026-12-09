# Resource authorization

The complete core resource-authorization policy, moved from [../AGENTS.md](../AGENTS.md); the guide keeps the hard rules in short form. Read this before changing authorization, ownership edges, storage privacy, streams or migrations.

HTTP authentication installs an immutable principal scope for both regular and
stream routes. `primitives.WithAccessScope` and `CanAccessResource` define one
record-visibility policy: backing threads inherit their canonical owner, cards
inherit their board, and evidence inherits every referenced private resource.
Only the private owner retains ordinary access; PM designation grants no extra
read authority. Runner endpoints may load turn envelopes solely to validate a
claim/lease, then bind business reads and proposals to the requesting owner.
Unrelated humans, agents, and anonymous development readers remain excluded.

Canonical text/JSON, event payloads, notification triggers, plans, work metadata,
observations/evidence and runs participate in inherited ownership. Metadata and
observations constrain the whole card before projection or search. Migration 55 backfills
`resource_access_edges`; database triggers maintain that index atomically with
canonical JSON/scalar writes, including imports. Migration 56 reconciles earlier
55 previews with metadata edges and the normalized project/wakeup indexes.
Migrations 57/58 reconcile every ref-bearing source and blob manifest, including
scalar-vs-structured parsing in already-applied previews. Migration 59 repairs
legacy prose reference candidates and marks preexisting series summaries whose
full contributor provenance cannot be reconstructed. Those streams remain hidden
when the reader has any denied contributor; ordinary appends do not clear the
uncertainty. Adapter last_push is suppressed for partial-visibility readers.
Migration 60 repairs NUL-truncated indexes and replaces legacy scalar-function
triggers before rescanning manifests. Reference SQL helpers cast arguments to
BLOB; unsafe TEXT calls fail closed. User text/JSON and business SQL writes
reject NUL with invalid_request at HTTP boundaries. Only internally generated
ReferenceManifest values preserve arbitrary binary/legacy bytes; this exemption
skips text validation, never authorization. Do not cast user input to that type.
Blob validation uses the declared content type: binary bytes remain binary even
when they parse as JSON. Binary manifests still scan every byte for ownership.
Reference matching treats controls and invalid UTF-8 as boundaries on both sides;
only identifier continuations suppress a boundary (with paired Markdown wrappers).
`resourceaccess.OwnershipSources` drives atomic triggers; `ReferenceAtoms` scans
nested JSON values/keys and typed refs in text with shared normalization. Prose candidates retain the original text so legacy IDs containing punctuation
or internal whitespace can match complete identities. Migration 61 resolves prose
inheritance at write time and on identity/alias/revision changes, including targets
created after the prose. Reads traverse materialized mention edges and fixed-size
exact-atom keys. Regular GET requests reuse an immutable denial snapshot only when
the authorization epoch still matches within the consuming statement; a mismatch
falls back to the canonical graph. Rebinding a scope clears its request state.
Inbox SSE starts a new epoch-validated read boundary on every tick and retains
no request snapshot across ticks. Other streams and transactional reads evaluate
the canonical graph directly.
Migration 62 backfills PM and inbox provenance and repairs virtual revision
identities when a parent arrives after its revisions. PM initialization installs
its body-reference triggers atomically with the table; retain separate `(kind,id)`
contributors even though inherited privacy follows PM IDs across kinds. Inbox
parent columns contribute both raw atoms and typed refs, including legacy aliases.
Canonical inbox collections use their indexed SQL visibility and batch metadata
hydration; avoid rebuilding authorization for every already-filtered ordinary row.
Migration 63 indexes ancillary profile fields without making profile denials
resource identities: those denials are graph leaves. Host/auth/actor profiles
remain scoped. Bind cached denial rows as data, never literal SQL, and avoid
repeated CTE references that duplicate the ownership graph during SQLite
preparation. Read selector checks reuse the epoch-validated request snapshot;
transactional mutation checks, including Overview visits, always evaluate their
current graph. Read closures may be shared only with bounded storage keyed by
database identity, ActorID, and authorization epoch. Every consuming
statement must retain epoch validation and canonical fallback.
Use the registered SQLite driver so the reference scalar functions are available
to imports. Structured JSON contributes atoms, not whole container serialization;
scalar text preserves even JSON-shaped IDs. Keep this distinction in new fields.
Blob writers publish `content_refs_json` atomically with metadata. Startup never
reads historical blobs or schedules retries. Unindexed/unavailable old blobs
remain inaccessible; explicit maintenance is separate from readiness. Document search inherits private comments
and revision content before MATCH/rank/limit. Series rollups retain reference
provenance after compaction; full adapter data deletion removes that provenance. Ambiguous preview57 ledger
atoms are conservatively retained because compacted historical states cannot be
reconstructed; never remove them speculatively.
Migration 111 keys revision and revision-artifact reference edges by their
document (`document_history` source kind). A document, its revisions and their
artifacts share one denial outcome, so superseded revisions still constrain the
document and every revision, but each target is stored once per document rather
than once per revision. Triggers redirect those edge inserts; an artifact shared by
several documents or backing a card revision keeps its own edges. A bounded maintenance cursor moves
legacy per-revision edges after startup; never drop superseded revision targets.
Migration 142 keeps a card revision artifact's complete raw reference edges but
stores only its reference atoms in `artifacts.content_refs_json`; the prose body
used to contribute the whole string plus a `$anx-ref-text$` candidate. The
artifact update trigger recognizes exactly that prune on a card-revision
artifact whose content hash still matches and skips the edge rebuild; every
other update rebuilds normally. A bounded `resource_access_card_manifest_job`
cursor prunes legacy manifests by artifact id, verifies the authoritative
revision content first, and leaves a manifest untouched when another writer
changed it or when its content cannot be loaded or verified. A revision that
cannot be loaded is skipped and logged, and the cursor still advances past it,
so one bad row cannot wedge the job. No decision and no revision content byte
changes.
Migration 156 bounds prose amplification in the edge ledger. Atoms longer than
256 bytes are stored once in `resource_access_atom_bodies` and the edge row
keeps a fixed-size `$anx-ref-body$` sentinel plus `ref_external`. The compact
digest remains the digest of the original atom, so exact legacy-ID matches,
including IDs created later, still hit `idx_access_compact_target`. Prose
resolution reads that one shared body; a missing body fails closed. Short
atoms, and any legacy ID that only looks like a sentinel, stay inline. The
rewrite is a bounded cursor: each batch commits on its own, and a mismatch
between a sentinel, its body and its compact digest aborts the upgrade.
Migration 170 stores a root atom for compact card-update events. The root
points to an immutable tree of shared reference atoms extracted from the
original authorization inputs. The first delta for a pre-170 card builds its manifest inside the writer
transaction. Later additions and removals reuse unchanged branches. The root retains the historical event decision after a
reference disappears from the current card or resolves to a private resource
later. For work annotation removals, the delta stores previous indexes so a
private removed value is absent from the newly visible event. Board updates
retain both sides of changed lists in their authorization inputs, matching the
legacy event. Event attachment and initial manifest nodes commit atomically.
Keep the manifest table and root column together in SQLite backups and copies.
The preceding binary reads the stored root through its existing edge graph,
writes legacy events with a NULL root, and shows scalar changes and the event
summary. It displays list delta extensions as raw JSON. Use current storage
maintenance binaries for access-ledger rebuilds on a database with these roots.
A workspace with the optional scope-format fence rejects an older core at
startup once its migration ledger contains 170. Upgrade each fenced workspace
under its serving lease. Existing history needs no backfill. Metadata updates
maintain alias rows only for changed evidence records and retain existing
ownership edges while any metadata or refresh field still contributes the atom.

A pinned resource read can specialize its SQL when the same read-only SQLite
transaction proves private mode is on, provenance is ready, and no scan is pending. The proof belongs
to the transaction and principal. Pending scans, borrowed writers and explicit
denial-graph queries use the complete policy. The brief closes this snapshot
after loading ruling proposals and before writing the response.

Event content and navigational `ref_edges` also commit in a single transaction.
Filtering a linked plan suppresses its stored refs and titles, not merely live
reference previews. Never serialize a shared maintenance error to a reader.
Migration 139 makes auth audit rows auth-admin-only at the repository read, not
only in the HTTP handler. `auth_audit_events` is no longer a filter source, so
audit metadata contributes no per-row `filter/auth_audit_events` edges and no
inbox invalidation. The migration only drops the old filter triggers and
installs a durable cursor; a bounded maintenance job deletes existing edges in
chunks, cascading through the exact/compact/admission indexes. Audit rows and
payloads are retained unchanged, and non-admin or scoped readers fail closed.

All canonical, PM and command-center database access must use
`internal/resourceaccess` handles with the request context. Scoped SELECTs use
canonical ownership CTEs before limits, cursors, aggregates and joins. Transaction
loaders use the same policy. Emit only relation shadows named by the SQL, while
keeping the complete canonical ownership graph. A mutation can skip the graph
only after proving its denied-root set empty in that same transaction snapshot. Mutations resolve handles to canonical IDs, load
existing targets/destinations, and bind resource identities as SQL arguments;
the database handle checks those arguments (including encoded JSON) within the
write transaction. Never use raw connections, contextless queries, `main.` table
qualification, SELECTs through Exec, or literal resource IDs to bypass the scope.
A new resource table must join the policy's ownership graph and scoped relations.
Ancillary actor/auth/host/series/secrets readers and transactional response
loaders must retain scoped handles too. Durable authentication/grant invariants
may read canonical authority without returning profile or business content.

Migrations 64/65 add board roles and the bounded evidence projection after main's
authorization history. Evidence records and alias keys are registered ownership
sources, inherit their card, and constrain that card when they reference private
resources. Their tables and views use scoped relations before lookup limits.
`source_refs` and metadata plans inherit through `work_metadata.metadata_json`;
card plans inherit through `card_plans.body_json`. Inbox summary counts and pages
the scoped `derived_inbox_items` relation in SQL. Do not add independent payload
authorization or bypass scoped handles for these projections.

`internal/storage/testdata/resource_access_storage.json` classifies every live
column (including PM/investigation schemas, generated columns and views) and
fingerprints persistence writers plus transitive helper callers in internal/cmd.
New fields and changed writers require an explicit storage privacy review.
`make access-inventory` (from the repo root) refreshes fingerprints, marks new
fields UNCLASSIFIED and reformats the file; classify them deliberately and
retain executable ownership/filter bindings. The field-driven regression must
cover every indexed source/column. The inventory merges per entry rather than
per line (`.gitattributes` plus `make install-hooks`), so two branches that
classify different columns rebase without a conflict; a rebase that lands new
schema still needs `make access-inventory` to refresh writer fingerprints.

Watch Trends admission (`trendsAdmit`) admits every active human principal
(one unique seek on `agents(actor_id)`). Humans already administer the
workspace as auth admins, Trends serves only aggregates and principal rankings,
and a person must never be locked out of their own workspace's trends by an
item another human, or an agent, keeps private. In a multi-human workspace the
aggregates therefore cover other people's private resources; no item-level read
is granted. A non-human reader keeps the exact rule (`admissionLedgerCTE`): it
is admitted only when no root, including an unknown artifact, is denied to it.
Ordinary reads, candidate admission, streams and mutations are unchanged.

Migration 132 adds `host_sponsors`, the human a host acts for, fixed when the
host is created. A headless host's sponsor is the human who issued its
enrollment token. A device-flow host's sponsor is its approver only when the
approver is the workspace's sole active human at approval and again at
completion. Sponsorship currently grants nothing: it was the Trends delegation
input before every human was admitted, and it is kept as recorded provenance.

Migration 133 adds persona archive (`host_agents.archived_at`,
`archived_reason`, `restored_at`, all identity metadata). Archive revokes the
principal's tokens and sessions and refuses it at bearer authentication,
bridge admission and wake routing. Only human auth-admins archive or restore, and a revoked
principal cannot be either. A manual archive reserves the name; an inactive
(sweep) archive is cleared by the next valid host-signed assertion for the
name. Roster summaries (`GET /hosts`, `/hosts/{id}`, `/agents`, `/agents/{id}`,
Overview) carry `last_used_at`, the principal's newest token time, only for
human or auth-admin readers; it is omitted for everyone else, and for a request
with no cached principal.

Keep authorization separate from lifecycle filtering. Missing records may retain
legacy semantics, but a known inaccessible record must never be treated as
public. Never cache visibility decisions for an SSE connection. The event stream creates
a fresh epoch-validated read snapshot per bounded page. Its internal
`event_stream_positions` view exposes only immutable ID/timestamp traversal
metadata, allowing bounded progress over hidden rows. Never serialize those
positions; payloads must load through the scoped `events` relation before decoding.
Client resume IDs must authorize through the same event relation; hidden and
unknown IDs seed head identically. Empty pages advance silently within a fixed
2000-candidate chunk budget. Chunks with remaining positions continue immediately after
yielding; hidden backlog must never add poll-timer waits to visible delivery.
Keepalive cadence and visible-count continuation markers must never depend on hidden backlog or progress.
The event pager alone may narrow cached denial bindings to its explicit page keys
and batch-reference keys; parent denial propagation and the consuming statement's
epoch fallback must remain intact. Never reuse that context for a general read.
Agent notification receipt streams must not reload a thread's full wakeup history
on each poll: page indexed snapshot positions, then replay the append-only update
log. Hidden or trashed positions stay inside the connection and emit no SSE controls.
Reuse the shared bounded denial cache for stable receipt ancestry. New isolated
wakeup leaves check current materialized exact/prose references against that
ancestry; cross-receipt references and every existing ownership input invalidate
it. Payload reads validate the full authorization epoch in the consuming scoped
statement and retain canonical fallback. Visibility replay retains its position
across epoch changes and checks the update log before each replay page. Migration
69 installs schema and metadata only, without copying historical receipts or
indexing populated tables. Accepted resumes page the canonical receipt table
through its released ordering index; the update log contains only new writes.
Shared cached projections with inaccessible contributors are unavailable to the reader;
a reader-filtered projection must never replace canonical derived state.

`CanonicalMaintenanceContext` is restricted to namespace allocation, quota
accounting, canonical projection/blob-ledger maintenance, shared-blob reference
counts and purge ownership retention. Purges must retain authorization before
deleting ownership edges; tombstoned handles remain reserved. Those paths must
not return unfiltered record data to HTTP callers. Ordinary reads and business
mutations must retain the request scope.

Usage, rebuild results and quota-error record/blob totals must use reader scope;
quota enforcement remains canonical. Database file bytes describe shared physical
infrastructure, not the number or contents of accessible workspace records.

The route matrix in `internal/server/testdata/resource_access_routes.json` must
classify each exact method/path in the generated contract route inventory.
`TestResourceAccessRouteInventory` fails on new, stale or unsupported entries.
Mounted-route checks also compare actual registration and authentication
classifiers; direct mux additions cannot bypass the inventory. Exemptions are
restricted to reviewed service boundaries and exercised for data disclosure.
Every record/collection/reference-read/reference-write/stream entry is exercised against a
private board with a public card thread, using both a stranger and an unauthorized
agent. Identity/transport-only exemptions require an explicit rationale. Extend
the fixture and the scoped store/SSE regressions when adding a resource relation.
Reference-read batches authorize each candidate through scoped loaders and may
echo requested identities without metadata. Their JSON decoding retains text,
size and syntax validation; reference writes retain whole-body ownership checks.
