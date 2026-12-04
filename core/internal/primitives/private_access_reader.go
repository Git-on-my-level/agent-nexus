package primitives

import (
	"context"
	"database/sql"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

type privateAccessReaderKey struct{}
type privateAccessSettledReadKey struct{}

// WithPrivateAccessIndex enables the installed workspace's reader switch.
// Keep this on the parent context so rebinding a principal or opening a
// stream page continues to check the mode in the consuming SQL snapshot.
func WithPrivateAccessIndex(ctx context.Context) context.Context {
	return context.WithValue(ctx, privateAccessReaderKey{}, true)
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
		// Probe in the same transaction as the consuming read.
		var mode string
		if q.QueryRowContext(ctx, resourceaccess.PrivateAccessReadModeSQL).Scan(&mode) == nil {
			switch mode {
			case "off":
				return withReleasedAccessReader(ctx)
			case "independent":
				return withSettledPrivateAccessReader(ctx)
			}
		}
	}
	return ctx
}

func withSettledPrivateAccessReader(ctx context.Context) context.Context {
	return context.WithValue(ctx, privateAccessSettledReadKey{}, true)
}

func privateAccessSettledRead(ctx context.Context) bool {
	settled, _ := ctx.Value(privateAccessSettledReadKey{}).(bool)
	return settled && privateAccessReader(ctx)
}

func canCompileSettledPrivateAccess(query string) bool {
	query = strings.ToLower(query)
	return !strings.Contains(query, "_anx_") && !strings.Contains(query, "resource_access_external_edges")
}

const privateAccessSettingsCTE = `_anx_private_settings(mode,pending,seeded,independent) AS MATERIALIZED (
SELECT mode,p.singleton IS NOT NULL,COALESCE(p.phase>=2,1),i.enabled
FROM main.ra_private_control c
CROSS JOIN main.ra_private_independent i
LEFT JOIN main.ra_private_pending_scan p ON p.singleton=c.singleton
WHERE c.singleton=1 AND i.singleton=1)`

const privateAccessOn = `(SELECT mode FROM _anx_private_settings)='on'`
const privateAccessReady = `(SELECT pending FROM _anx_private_settings)=0`
const privateAccessIndependent = `(SELECT independent FROM _anx_private_settings)=1`
const privateAccessClosureSeeded = `(SELECT seeded FROM _anx_private_settings)`
const privateAccessSettled = `(SELECT mode='on' AND independent AND NOT pending FROM _anx_private_settings)=1`

func choosePrivateAccess(kind, old, next string) string {
	return privateAccessDecision(kind, old, next, next, privateAccessReady)
}

func choosePrivateAccessVertex(scope AccessScope, metric, kind, id, old string) string {
	return privateAccessDecision(metric, old, privateAccessVisible(scope, kind, id),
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

func privateAccessDuringScan(ready, pending string) string {
	return `CASE WHEN ` + privateAccessReady + ` THEN (` + ready + `) ELSE (` + pending + `) END`
}

// Search the specified vertex's owner key. SQLite's owner column has no
// affinity, preserving legacy numeric-owner semantics.
func privateAccessVisible(scope AccessScope, kind, id string) string {
	return "(" + privateAccessOwnerVisible(scope, kind, id) + " AND " + privateAccessDuringScan("1", privateAccessPendingVertex(scope, kind, id)) + ")"
}

func privateAccessOwnerVisible(scope AccessScope, kind, id string) string {
	// There is at most one allowed conditional label for an ordinary reader
	// in this PK range. A matching PM self-scope uses the unconditional key.
	return `NOT EXISTS(SELECT 1 FROM main.ra_private_closure own WHERE own.kind=` + kind +
		` AND own.id=CAST(` + id + ` AS TEXT) AND (` + candidateRootConstraintSQL(scope, "own") + `))`
}

func privateAccessActive(scope AccessScope) string {
	active := `EXISTS(SELECT 1 FROM main.ra_private_roots p WHERE p.unconditional=1)`
	if scope.ActorID == "" || scope.ActorID != scope.PMActorID {
		actor := "'" + strings.ReplaceAll(scope.ActorID, "'", "''") + "'"
		base := `EXISTS(SELECT 1 FROM main.ra_private_roots p WHERE p.unconditional=0 AND p.owner`
		active += " OR " + base + "<" + actor + ") OR " + base + ">" + actor + ")"
	}
	return "(" + active + ")"
}

func privateAccessCleanRef(scope AccessScope, value string, folded bool) string {
	ready := privateAccessSettledRef(scope, value, folded)
	return privateAccessDuringScan(ready, privateAccessPendingRef(scope, value, folded)+
		` AND (NOT (`+privateAccessIndependent+`) OR (`+ready+`))`)
}

func privateAccessSettledRef(scope AccessScope, value string, folded bool) string {
	match := `p.ref=` + value
	if folded {
		match = `p.atom=unhex(` + resourceaccess.AtomKeySQL(value) + `)`
	}
	return `NOT EXISTS(SELECT 1 FROM main.ra_private_spellings p WHERE ` + match +
		` AND p.mode='selector' AND p.is_ref=1 AND NOT (` + privateAccessOwnerVisible(scope, "p.kind", "p.id") + `))`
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

func privateAccessCleanAtoms(scope AccessScope, atoms string, input ...string) string {
	ready := privateAccessSettledAtoms(scope, atoms)
	pending := privateAccessPendingAtoms(scope, atoms) + ` AND (NOT (` + privateAccessIndependent + `) OR (` + ready + `))`
	if len(input) != 0 {
		pending = `CASE WHEN length(CAST(` + input[0] + ` AS BLOB))>262144 THEN 0 ELSE ` + pending + ` END`
	}
	return privateAccessDuringScan(ready, pending)
}

func privateAccessSettledAtoms(scope AccessScope, atoms string) string {
	return `CASE WHEN ` + privateAccessActive(scope) + ` THEN NOT EXISTS(
SELECT 1 FROM json_each(` + atoms + `) j WHERE NOT (` + privateAccessCleanAtom(scope, "j.value") + `)) ELSE 1 END`
}

// The three disjoint index ranges skip labels the reader is allowed to see.
func privateAccessDeniedLabels(scope AccessScope) string {
	base := `SELECT kind,id FROM main.ra_private_closure INDEXED BY ra_private_closure_owner WHERE ` + privateAccessOn
	labels := base + ` AND unconditional=1`
	if scope.ActorID == "" || scope.ActorID != scope.PMActorID {
		actor := "'" + strings.ReplaceAll(scope.ActorID, "'", "''") + "'"
		labels += ` UNION ALL ` + base + ` AND unconditional=0 AND owner<` + actor +
			` UNION ALL ` + base + ` AND unconditional=0 AND owner>` + actor
	}
	return labels
}

func privateAccessDeniedCTEs(scope AccessScope, released string) string {
	released = strings.ReplaceAll(released, "_anx_denied", "_anx_released_denied")
	return privateAccessSettingsCTE + ", " + released + `, _anx_denied(kind,id) AS MATERIALIZED (
SELECT kind,id FROM _anx_released_denied WHERE NOT (` + privateAccessOn + `)
UNION SELECT kind,id FROM (` + privateAccessDeniedLabels(scope) + `)
UNION ` + privateAccessPendingRows(scope) + `)`
}

const privateAccessAtomInput = "(SELECT atoms FROM _anx_private_input)"
const privateAccessAtomInputCTE = "_anx_private_input(atoms) AS (VALUES(?))"

func privateAccessSettledValuesAllowed(ctx context.Context, q queryRower, scope AccessScope, atoms string) (bool, error) {
	var allowed bool
	err := q.QueryRowContext(ctx, "WITH RECURSIVE "+privateAccessAtomInputCTE+
		" SELECT "+privateAccessSettledAtoms(scope, privateAccessAtomInput), atoms).Scan(&allowed)
	return allowed, err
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
	const atomInput = privateAccessAtomInput
	cte := privateAccessAtomInputCTE
	var mode string
	_, inTx := q.(*sql.Tx)
	if candidate || inTx {
		if err := q.QueryRowContext(ctx, resourceaccess.PrivateAccessModeSQL).Scan(&mode); err != nil {
			return false, err
		}
		// Off and compare need only the released mode probe. Check independent
		// readiness for on in the same snapshot before choosing private SQL.
		if mode == "on" && inTx {
			if err := q.QueryRowContext(ctx, resourceaccess.PrivateAccessReadModeSQL).Scan(&mode); err != nil {
				return false, err
			}
			if mode == "independent" {
				return privateAccessSettledValuesAllowed(ctx, q, scope, atoms)
			}
		}
	}
	var legacy string
	if candidate {
		if mode == "off" {
			denied, err := candidateValuesDenied(ctx, q, scope, atoms)
			return !denied, err
		}
		cte += ", " + privateAccessSettingsCTE + ", " + admissionLedgerCTE(scope)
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
		cte += ", " + accessReaderCTEs(scope, legacy, nil, false, false, mode != "off", false)
	}
	var allowed bool
	decision := legacy
	if mode != "off" {
		decision = choosePrivateAccess("'selector'", legacy, privateAccessCleanAtoms(scope, atomInput))
	}
	query := "WITH RECURSIVE " + cte + " SELECT " + decision
	err := q.QueryRowContext(ctx, query, atoms).Scan(&allowed)
	return allowed, err
}

func privateAccessSeriesDefinition(scope AccessScope, settled bool) string {
	const prefix = `substr(json_array(def.name),1,length(json_array(def.name))-1)||','`
	const seriesRange = `p.kind='series' AND p.id>=` + prefix + `||'"' AND p.id<` + prefix + `||'#'`
	unknown := privateAccessSeriesUnknownActive(scope) + ` AND EXISTS(SELECT 1 FROM main.resource_access_series_unknown u WHERE u.series=def.name)`
	denied := `EXISTS(SELECT 1 FROM main.ra_private_closure p WHERE ` + seriesRange +
		` AND (` + candidateRootConstraintSQL(scope, "p") + `))`
	if settled {
		return "(" + denied + " OR " + unknown + ")"
	}
	pending := `NOT COALESCE(` + resourceaccess.CompactReaderSQL + `,0) OR
EXISTS(SELECT 1 FROM (` + privateAccessPendingRows(scope) + `) p WHERE ` + seriesRange + `)`
	return `((` + unknown + `) OR (` + denied + `) OR ` + privateAccessDuringScan("0", pending) + `)`
}

// Unknown streams lack a source key to prove. Until seeding finishes, an
// empty private root probe is insufficient to reveal their rows or metadata.
func privateAccessSeriesUnknownActive(scope AccessScope) string {
	active := privateAccessActive(scope)
	return privateAccessDuringScan(active, `NOT (`+privateAccessClosureSeeded+`) OR `+active)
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
