package primitives

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

type privateAccessReaderKey struct{}

// Only a read-only transaction can prove that the switch and scan readiness
// cannot change before a consuming statement runs.
type privateReadProof struct {
	mode    string
	settled bool
}

func pinnedPrivateRead(ctx context.Context, db queryRower, scope AccessScope) privateReadProof {
	pin, ok := ctx.Value(pinnedDenialKey{}).(pinnedDenial)
	if ok && pin.db == db && pin.scope == scope && pin.snapshot.livePrivateRead() {
		return pin.snapshot.privateRead
	}
	return privateReadProof{}
}

func (s *denialSnapshot) livePrivateRead() bool {
	if s.privateRead.mode == "" {
		return false
	}
	live, ok := pointSnapshots.Load(s.pointToken)
	return ok && live == s
}

// readPrivateProof proves the reader state with the one shared definition of
// settled: the switch is on, the independent writer owns the projection and no
// scan is pending. Only then may a reader consult the projection alone.
func readPrivateProof(ctx context.Context, db queryRower) (privateReadProof, error) {
	var proof privateReadProof
	err := db.QueryRowContext(ctx, resourceaccess.PrivateReadProofSQL).Scan(&proof.mode, &proof.settled)
	if errors.Is(err, sql.ErrNoRows) {
		return privateReadProof{}, nil
	}
	if err != nil {
		return proof, err
	}
	// A re-match this writer alone queued leaves it settled for its own reads.
	if !proof.settled && proof.mode == "on" && resourceaccess.PrivateOwnPassSettled(ctx, db) {
		proof.settled = true
	}
	// A retired workspace has no legacy reader for the unsettled shape.
	return proof, resourceaccess.RequirePrivateReadable(ctx, db, proof.mode, proof.settled)
}

// settledPrivateProbe reports a settled reader before a dynamic probe would
// name the legacy ledger. A settled pooled read is replaced by the proven SQL,
// so the probe's shortcut is never needed there.
func settledPrivateProbe(ctx context.Context, db queryRower) bool {
	if !privateAccessReader(ctx) {
		return false
	}
	proof, err := readPrivateProof(ctx, db)
	return err == nil && proof.settled
}

func (proof privateReadProof) shape() privateReadShape {
	if proof.settled {
		return settledPrivateRead
	}
	return dynamicPrivateRead
}

// privateShape is the shape a snapshot's statements may use: a pinned proof
// that is still live, or a proof made in the consuming statement's snapshot.
func (s *denialSnapshot) privateShape() privateReadShape {
	if s != nil && s.privateRead.settled && (s.statementProof || s.livePrivateRead()) {
		return settledPrivateRead
	}
	return dynamicPrivateRead
}

// provenPrivateRead is the SQL a pooled read runs once the storage connector
// has proven the reader state in the same snapshot. An empty result keeps the
// dynamic statement, which decides the state inside SQL.
func provenPrivateRead(c context.Context, query string, proof resourceaccess.PrivateReadProof, released func(context.Context, string) string) string {
	switch {
	case proof.Mode == "off":
		if released == nil {
			return ""
		}
		return released(withReleasedAccessReader(c), query)
	case proof.Settled:
		snapshot := &denialSnapshot{candidates: true, statementProof: true,
			privateRead: privateReadProof{mode: proof.Mode, settled: true}}
		return scopeReadWithSnapshot(c, query, snapshot)
	}
	return ""
}

type privateReadShape uint8

// A settled statement reads the independent writer's own copies of the
// derived relations a consumer names. They keep the legacy columns and key
// spellings (including the tombstone origin), so routing is unchanged.
var settledPrivateRelations = []struct {
	legacy  *regexp.Regexp
	private string
}{
	{regexp.MustCompile(`\bresource_access_identities\b`), "ra_private_identities"},
	{regexp.MustCompile(`\bidx_access_identity_key\b`), "ra_private_identity_key"},
	{regexp.MustCompile(`\bresource_access_tombstones\b`), "ra_private_provenance_tombstones"},
	{regexp.MustCompile(`\bidx_resource_access_tombstones_kind_ref\b`), "ra_private_tombstone_ref"},
	{regexp.MustCompile(`\bresource_access_series_unknown\b`), "ra_private_series_unknown"},
}

// deferredPrivateVisible lets a statement built before its proof is known
// carry both decisions. A settled statement keeps only the projection branch
// so its text never names a legacy relation; others keep the dynamic branch.
func deferredPrivateVisible(scope AccessScope, kind, id, dynamic string) string {
	return deferredPrivateRead(privateAccessOwnerVisible(scope, kind, id), dynamic)
}

func deferredPrivateRead(settled, dynamic string) string {
	return deferredPrivateStatement("("+settled+")", "("+dynamic+")")
}

// The settled text is encoded so no value inside it can close the comment.
func deferredPrivateStatement(settled, dynamic string) string {
	return "/*anx-private-settled:" + base64.RawURLEncoding.EncodeToString([]byte(settled)) + "*/" + dynamic + "/*anx-private-end*/"
}

var deferredPrivateSegment = regexp.MustCompile(`(?s)/\*anx-private-settled:([A-Za-z0-9_-]*)\*/.*?/\*anx-private-end\*/`)

func settledDeferredSQL(query string) string {
	return deferredPrivateSegment.ReplaceAllStringFunc(query, func(segment string) string {
		encoded := deferredPrivateSegment.FindStringSubmatch(segment)[1]
		settled, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil {
			return "_anx_invalid_deferred_read"
		}
		return string(settled)
	})
}

func settledPrivateRelationsSQL(query string) string {
	if strings.Contains(query, "/*anx-private-settled:") {
		query = settledDeferredSQL(query)
	}
	for _, relation := range settledPrivateRelations {
		if strings.Contains(query, "resource_access_") || strings.Contains(query, "idx_") {
			query = relation.legacy.ReplaceAllLiteralString(query, relation.private)
		}
	}
	return query
}

// seriesUnknownTable holds streams whose compacted history lost contributors.
// The independent writer keeps its own copy; the legacy set is retired.
func (shape privateReadShape) seriesUnknownTable() string {
	if shape == settledPrivateRead {
		return "main.ra_private_series_unknown"
	}
	return "main.resource_access_series_unknown"
}

const (
	dynamicPrivateRead privateReadShape = iota
	settledPrivateRead
)

// WithPrivateAccessIndex enables the installed workspace's reader switch.
// Keep this on the parent context so rebinding a principal or opening a
// stream page continues to check the mode in the consuming SQL snapshot.
func WithPrivateAccessIndex(ctx context.Context) context.Context {
	return context.WithValue(ctx, privateAccessReaderKey{}, true)
}

// WithServingPrivateAccessIndex applies the serving process's reader switch:
// the one wiring HTTP requests and background loops share, so a loop never
// compiles the legacy reader that a retired workspace no longer has.
func WithServingPrivateAccessIndex(ctx context.Context) context.Context {
	if resourceaccess.PrivateAccessReleaseAEnabled() {
		return WithPrivateAccessIndex(ctx)
	}
	return ctx
}

func privateAccessReader(ctx context.Context) bool {
	enabled, _ := ctx.Value(privateAccessReaderKey{}).(bool)
	return enabled
}

func withReleasedAccessReader(ctx context.Context) context.Context {
	return context.WithValue(ctx, privateAccessReaderKey{}, false)
}

func privateAccessReadContext(ctx context.Context, q resourceaccess.QueryRower) context.Context {
	if _, inTx := q.(*sql.Tx); inTx && privateAccessReader(ctx) {
		scope, _ := accessScopeFrom(ctx)
		if proof := pinnedPrivateRead(ctx, q, scope); proof.mode != "" {
			if proof.mode == "off" {
				return withReleasedAccessReader(ctx)
			}
			return ctx
		}
		// Unpinned and borrowed write transactions must probe their current state.
		var mode string
		if q.QueryRowContext(ctx, resourceaccess.PrivateAccessModeSQL).Scan(&mode) == nil && mode == "off" {
			return withReleasedAccessReader(ctx)
		}
	}
	return ctx
}

const privateAccessSettingsCTE = `_anx_private_settings(mode,pending,seeded) AS MATERIALIZED (
SELECT mode,p.singleton IS NOT NULL,COALESCE(p.phase>=2,1)
FROM main.ra_private_control c LEFT JOIN main.ra_private_pending_scan p USING(singleton)
WHERE c.singleton=1)`

const privateAccessOn = `(SELECT mode FROM _anx_private_settings)='on'`
const privateAccessReady = `(SELECT pending FROM _anx_private_settings)=0`
const privateAccessClosureSeeded = `(SELECT seeded FROM _anx_private_settings)`

func (shape privateReadShape) choosePrivateAccess(kind, old, next string) string {
	if shape == settledPrivateRead {
		return next
	}
	return privateAccessDecision(kind, old, next, next, privateAccessReady)
}

func (shape privateReadShape) choosePrivateAccessVertex(scope AccessScope, metric, kind, id, old string) string {
	if shape == settledPrivateRead {
		return privateAccessOwnerVisible(scope, kind, id)
	}
	return privateAccessDecision(metric, old, shape.privateAccessVisible(scope, kind, id),
		privateAccessOwnerVisible(scope, kind, id), privateAccessClosureSeeded)
}

func privateAccessDecision(kind, old, next, compare, ready string) string {
	// Keep a single copy of the legacy predicate. SQLite expands every CTE
	// reference while preparing the statement, even inside a dead CASE arm.
	// OFFSET prevents flattening the one-row subquery into both CASE arms.
	return `CASE WHEN ` + privateAccessOn + ` THEN (` + next + `) ELSE (
SELECT CASE WHEN (SELECT mode FROM _anx_private_settings)='compare' AND ` + ready +
		` THEN anx_private_access_compare(` + kind + `,_anx_legacy.allowed,(` + compare + `)) ELSE _anx_legacy.allowed END
FROM (SELECT (` + old + `) AS allowed LIMIT 1 OFFSET 0) _anx_legacy) END`
}

func (shape privateReadShape) privateAccessDuringScan(ready, pending string) string {
	if shape == settledPrivateRead {
		return ready
	}
	return `CASE WHEN ` + privateAccessReady + ` THEN (` + ready + `) ELSE (` + pending + `) END`
}

// Search the specified vertex's owner key. SQLite's owner column has no
// affinity, preserving legacy numeric-owner semantics.
func (shape privateReadShape) privateAccessVisible(scope AccessScope, kind, id string) string {
	if shape == settledPrivateRead {
		return privateAccessOwnerVisible(scope, kind, id)
	}
	return "(" + privateAccessOwnerVisible(scope, kind, id) + " AND " + shape.privateAccessDuringScan("1", privateAccessPendingVertex(kind, id)) + ")"
}

func privateAccessOwnerVisible(scope AccessScope, kind, id string) string {
	// There is at most one allowed conditional label for an ordinary reader
	// in this PK range.
	return `NOT EXISTS(SELECT 1 FROM main.ra_private_closure own WHERE own.kind=` + kind +
		` AND own.id=CAST(` + id + ` AS TEXT) AND (` + candidateRootConstraintSQL(scope, "own") + `))`
}

func privateAccessActive(scope AccessScope) string {
	actor := "'" + strings.ReplaceAll(scope.ActorID, "'", "''") + "'"
	base := `EXISTS(SELECT 1 FROM main.ra_private_roots p WHERE p.unconditional=0 AND p.owner`
	return "(" + `EXISTS(SELECT 1 FROM main.ra_private_roots p WHERE p.unconditional=1)` + " OR " + base + "<" + actor + ") OR " + base + ">" + actor + "))"
}

func (shape privateReadShape) privateAccessCleanRef(scope AccessScope, value string, folded bool) string {
	match := `p.ref=` + value
	if folded {
		match = `p.atom=unhex(` + resourceaccess.AtomKeySQL(value) + `)`
	}
	ready := `NOT EXISTS(SELECT 1 FROM main.ra_private_spellings p WHERE ` + match +
		` AND p.mode='selector' AND p.is_ref=1 AND NOT (` + privateAccessOwnerVisible(scope, "p.kind", "p.id") + `))`
	if shape == settledPrivateRead {
		return ready
	}
	return shape.privateAccessDuringScan(ready, privateAccessPendingRef(scope, value, folded))
}

func privateAccessCleanAtom(scope AccessScope, atom string) string {
	denied := `NOT (` + privateAccessOwnerVisible(scope, "p.kind", "p.id") + `)`
	exact := `EXISTS(SELECT 1 FROM main.ra_private_spellings p WHERE p.atom=unhex(` + resourceaccess.AtomKeySQL(atom) +
		`) AND p.mode='selector' AND ` + denied + `)`
	prose := `EXISTS(WITH RECURSIVE _anx_private_probes(probe) AS (
SELECT value FROM json_each(` + resourceaccess.ProseStartsSQL(atom) + `)
UNION ALL SELECT ` + resourceaccess.ProseNextSQL(atom, "q.probe") + `
FROM _anx_private_probes q CROSS JOIN main.ra_private_prose_prefixes n ON n.atom=unhex(json_extract(q.probe,'$.prefix')))
SELECT 1 FROM _anx_private_probes q CROSS JOIN json_each(q.probe,'$.keys') b
CROSS JOIN main.ra_private_spellings p ON p.prose_atom=unhex(b.value) AND p.is_ref=1 AND p.mode='selector'
WHERE CASE WHEN ` + resourceaccess.TextReferenceMatchSQL(atom, "p.ref") + ` THEN ` + denied + ` ELSE 0 END)`
	return `NOT (` + exact + ` OR ` + prose + `)`
}

func (shape privateReadShape) privateAccessCleanAtoms(scope AccessScope, atoms string, input ...string) string {
	ready := `CASE WHEN ` + privateAccessActive(scope) + ` THEN NOT EXISTS(
SELECT 1 FROM json_each(` + atoms + `) j WHERE NOT (` + privateAccessCleanAtom(scope, "j.value") + `)) ELSE 1 END`
	if shape == settledPrivateRead {
		return ready
	}
	pending := privateAccessPendingAtoms(scope, atoms)
	if len(input) != 0 {
		pending = `CASE WHEN length(CAST(` + input[0] + ` AS BLOB))>262144 THEN 0 ELSE ` + pending + ` END`
	}
	return shape.privateAccessDuringScan(ready, pending)
}

// The three disjoint index ranges skip labels the reader is allowed to see.
func privateAccessDeniedLabels(scope AccessScope) string {
	base := `SELECT kind,id FROM main.ra_private_closure INDEXED BY ra_private_closure_owner WHERE ` + privateAccessOn
	actor := "'" + strings.ReplaceAll(scope.ActorID, "'", "''") + "'"
	return base + ` AND unconditional=1` +
		` UNION ALL ` + base + ` AND unconditional=0 AND owner<` + actor +
		` UNION ALL ` + base + ` AND unconditional=0 AND owner>` + actor
}

func privateAccessDeniedCTEs(scope AccessScope, released string) string {
	released = strings.ReplaceAll(released, "_anx_denied", "_anx_released_denied")
	return privateAccessSettingsCTE + ", " + released + `, _anx_denied(kind,id) AS MATERIALIZED (
SELECT kind,id FROM _anx_released_denied WHERE NOT (` + privateAccessOn + `)
UNION SELECT kind,id FROM (` + privateAccessDeniedLabels(scope) + `)
UNION ` + privateAccessPendingRows() + `)`
}

func privateAccessValuesAllowed(ctx context.Context, q queryRower, scope AccessScope, atoms string, candidate bool) (bool, error) {
	if db, ok := q.(*sql.DB); ok {
		// Mode selection and legacy checks share this snapshot, including when
		// a mode change races the selector.
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return false, err
		}
		defer tx.Rollback()
		allowed, err := privateAccessValuesAllowed(ctx, tx, scope, atoms, candidate)
		if err != nil {
			return false, err
		}
		return allowed, tx.Commit()
	}
	const atomInput = "(SELECT atoms FROM _anx_private_input)"
	cte := "_anx_private_input(atoms) AS (VALUES(?))"
	proof := pinnedPrivateRead(ctx, q, scope)
	if _, inTx := q.(*sql.Tx); proof.mode == "" && (candidate || inTx) {
		// An unpinned selector proves the reader in this read transaction with
		// the one shared definition, so a settled check never compiles the
		// legacy admission candidate CTE.
		var err error
		if proof, err = readPrivateProof(ctx, q); err != nil {
			return false, err
		}
	}
	if proof.settled {
		return settledValuesAllowed(ctx, q, scope, atoms)
	}
	mode := proof.mode
	var legacy string
	if candidate {
		if mode == "off" {
			denied, err := candidateValuesDenied(ctx, q, scope, atoms)
			return !denied, err
		}
		cte += ", " + privateAccessSettingsCTE + ", " + admissionLedgerCTE(scope, dynamicPrivateRead)
		legacy = "CASE WHEN (SELECT active FROM _anx_admission_ledger)=0 THEN 1 ELSE NOT EXISTS(SELECT 1 FROM json_each(" +
			atomInput + ") j WHERE NOT (" + candidateCleanAtomSQL(scope, "j.value") + ")) END"
	} else {
		if mode == "off" {
			var hasDeniedRoot bool
			if err := q.QueryRowContext(ctx, "SELECT EXISTS ("+deniedRootSQL(scope)+")").Scan(&hasDeniedRoot); err != nil || !hasDeniedRoot {
				return !hasDeniedRoot, err
			}
		}
		var check string
		if strings.Contains(atoms, `"$anx-ref-text$`) {
			check = `SELECT EXISTS(SELECT 1 FROM json_each(` + atomInput + `) j CROSS JOIN _anx_denied_atoms d
WHERE j.value=d.ref COLLATE NOCASE OR (` + resourceaccess.TextReferenceCandidateSQL("j.value") +
				` AND d.typed AND ` + resourceaccess.TextReferenceMatchSQL("j.value", "d.ref") + `))`
		} else {
			check = strings.ReplaceAll(exactValueCheckSQL(), "?", atomInput)
		}
		legacy = "NOT (" + check + ")"
		if mode != "off" {
			legacy = "CASE WHEN EXISTS (" + deniedRootSQL(scope) + ") THEN " + legacy + " ELSE 1 END"
		}
		cte += ", " + accessReaderCTEs(scope, legacy, nil, false, false, mode != "off")
	}
	var allowed bool
	decision := legacy
	if mode != "off" {
		decision = dynamicPrivateRead.choosePrivateAccess("'selector'", legacy, dynamicPrivateRead.privateAccessCleanAtoms(scope, atomInput))
	}
	query := "WITH RECURSIVE " + cte + " SELECT " + decision
	err := q.QueryRowContext(ctx, query, atoms).Scan(&allowed)
	return allowed, err
}

func (shape privateReadShape) privateAccessSeriesDefinition(scope AccessScope) string {
	const prefix = `substr(json_array(def.name),1,length(json_array(def.name))-1)||','`
	const seriesRange = `p.kind='series' AND p.id>=` + prefix + `||'"' AND p.id<` + prefix + `||'#'`
	unknown := shape.privateAccessSeriesUnknownActive(scope) + ` AND EXISTS(SELECT 1 FROM ` + shape.seriesUnknownTable() + ` u WHERE u.series=def.name)`
	denied := `EXISTS(SELECT 1 FROM main.ra_private_closure p WHERE ` + seriesRange +
		` AND (` + candidateRootConstraintSQL(scope, "p") + `))`
	if shape == settledPrivateRead {
		return "((" + unknown + ") OR (" + denied + "))"
	}
	pending := `NOT COALESCE(` + resourceaccess.CompactReaderSQL + `,0) OR
EXISTS(SELECT 1 FROM (` + privateAccessPendingRows() + `) p WHERE ` + seriesRange + `)`
	return `((` + unknown + `) OR (` + denied + `) OR ` + shape.privateAccessDuringScan("0", pending) + `)`
}

// Unknown streams lack a source key to prove. Until seeding finishes, an
// empty private root probe is insufficient to reveal their rows or metadata.
func (shape privateReadShape) privateAccessSeriesUnknownActive(scope AccessScope) string {
	active := privateAccessActive(scope)
	return shape.privateAccessDuringScan(active, `NOT (`+privateAccessClosureSeeded+`) OR `+active)
}

func privateAccessInlineDecision(expression string) string {
	return "(WITH " + privateAccessSettingsCTE + " SELECT " + expression + ")"
}

func (s *Store) beginPrivateAccessRead(ctx context.Context) (context.Context, func(), error) {
	if _, scoped := accessScopeFrom(ctx); scoped && privateAccessReader(ctx) {
		return s.BeginResourceRead(ctx)
	}
	return ctx, func() {}, nil
}
