package primitives

import (
	"context"
	"database/sql/driver"
	"strings"
	"sync"

	"agent-nexus-core/internal/resourceaccess"

	"modernc.org/sqlite"
)

type privateAccessReaderKey struct{}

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

const privateAccessSettingsCTE = `_anx_private_settings(mode,pending) AS MATERIALIZED (
SELECT mode,EXISTS(SELECT 1 FROM main.ra_private_pending_scan) FROM main.ra_private_control WHERE singleton=1)`

const privateAccessOn = `(SELECT mode FROM _anx_private_settings)='on'`
const privateAccessReady = `(SELECT pending FROM _anx_private_settings)=0`

func choosePrivateAccess(old, next string) string {
	return `CASE WHEN ` + privateAccessOn + ` THEN (` + next + `)
WHEN (SELECT mode FROM _anx_private_settings)='compare' AND ` + privateAccessReady +
		` THEN anx_private_access_compare((` + old + `),(` + next + `)) ELSE (` + old + `) END`
}

func privateAccessFence(where string) string {
	return `CASE WHEN ` + privateAccessOn + ` AND NOT (` + privateAccessReady + `) THEN 0 ELSE (` + where + `) END`
}

// Search the specified vertex's owner key. SQLite's owner column has no
// affinity, preserving legacy numeric-owner semantics.
func privateAccessVisible(scope AccessScope, kind, id string) string {
	base := `EXISTS(SELECT 1 FROM main.ra_private_closure own WHERE own.kind=` + kind + ` AND own.id=CAST(` + id + ` AS TEXT)`
	denied := base + ` AND own.unconditional=1)`
	if scope.ActorID == "" || scope.ActorID != scope.PMActorID {
		actor := "'" + strings.ReplaceAll(scope.ActorID, "'", "''") + "'"
		conditional := base + ` AND own.unconditional=0 AND own.owner`
		denied += " OR " + conditional + "<" + actor + ") OR " + conditional + ">" + actor + ")"
	}
	return "NOT (" + denied + ")"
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
	match := `p.ref=` + value
	if folded {
		match = `p.atom=unhex(` + resourceaccess.AtomKeySQL(value) + `)`
	}
	return `NOT EXISTS(SELECT 1 FROM main.ra_private_spellings p WHERE ` + match +
		` AND p.mode='selector' AND p.is_ref=1 AND NOT (` + privateAccessVisible(scope, "p.kind", "p.id") + `))`
}

func privateAccessCleanAtom(scope AccessScope, atom string) string {
	denied := `NOT (` + privateAccessVisible(scope, "p.kind", "p.id") + `)`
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

func privateAccessCleanAtoms(scope AccessScope, atoms string) string {
	return `CASE WHEN ` + privateAccessActive(scope) + ` THEN NOT EXISTS(
SELECT 1 FROM json_each(` + atoms + `) j WHERE NOT (` + privateAccessCleanAtom(scope, "j.value") + `)) ELSE 1 END`
}

func privateAccessDeniedCTEs(scope AccessScope, released string) string {
	released = strings.ReplaceAll(released, "_anx_denied", "_anx_released_denied")
	return privateAccessSettingsCTE + ", " + released + `, _anx_denied(kind,id) AS MATERIALIZED (
SELECT kind,id FROM _anx_released_denied WHERE NOT (` + privateAccessOn + `)
UNION ALL SELECT p.kind,p.id FROM main.ra_private_closure p WHERE ` + privateAccessOn + `
AND ` + privateAccessReady + ` AND (` + candidateRootConstraintSQL(scope, "p") + `) GROUP BY p.kind,p.id)`
}

var privateAccessCounts struct {
	sync.Mutex
	decisions, mismatches uint64
}

func init() {
	sqlite.MustRegisterScalarFunction("anx_private_access_compare", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		old, next := args[0], args[1]
		// Visibility expressions return integer booleans or NULL. SQLite's
		// WHERE treats NULL and zero identically.
		privateAccessCounts.Lock()
		privateAccessCounts.decisions++
		if (old == int64(1)) != (next == int64(1)) {
			privateAccessCounts.mismatches++
		}
		privateAccessCounts.Unlock()
		return old, nil
	})
}

// TakePrivateAccessCompareCounts exposes only process-wide aggregate counts.
func TakePrivateAccessCompareCounts() (decisions, mismatches uint64) {
	privateAccessCounts.Lock()
	defer privateAccessCounts.Unlock()
	decisions, mismatches = privateAccessCounts.decisions, privateAccessCounts.mismatches
	privateAccessCounts.decisions, privateAccessCounts.mismatches = 0, 0
	return decisions, mismatches
}

func privateAccessValuesAllowed(ctx context.Context, q queryRower, scope AccessScope, atoms string, candidate bool) (bool, error) {
	const atomInput = "(SELECT atoms FROM _anx_private_input)"
	cte := "_anx_private_input(atoms) AS (VALUES(?))"
	var legacy string
	if candidate {
		cte += ", " + privateAccessSettingsCTE + ", " + admissionLedgerCTE(scope)
		legacy = "CASE WHEN (SELECT active FROM _anx_admission_ledger)=0 THEN 1 ELSE NOT EXISTS(SELECT 1 FROM json_each(" +
			atomInput + ") j WHERE NOT (" + candidateCleanAtomSQL(scope, "j.value") + ")) END"
	} else {
		var check string
		if strings.Contains(atoms, `"$anx-ref-text$`) {
			check = `SELECT EXISTS(SELECT 1 FROM json_each(` + atomInput + `) j CROSS JOIN _anx_denied_atoms d
WHERE j.value=d.ref COLLATE NOCASE OR (` + resourceaccess.TextReferenceCandidateSQL("j.value") +
				` AND d.typed AND ` + resourceaccess.TextReferenceMatchSQL("j.value", "d.ref") + `))`
		} else {
			check = strings.ReplaceAll(exactValueCheckSQL(), "?", atomInput)
		}
		legacy = "CASE WHEN EXISTS (" + deniedRootSQL(scope) + ") THEN NOT (" + check + ") ELSE 1 END"
		cte += ", " + accessReaderCTEs(scope, legacy, nil, false, false, true)
	}
	var allowed bool
	query := "WITH RECURSIVE " + cte + " SELECT " +
		privateAccessFence(choosePrivateAccess(legacy, privateAccessCleanAtoms(scope, atomInput)))
	err := q.QueryRowContext(ctx, query, atoms).Scan(&allowed)
	return allowed, err
}

func privateAccessSeriesDefinition(scope AccessScope) string {
	const prefix = `substr(json_array(def.name),1,length(json_array(def.name))-1)||','`
	return privateAccessActive(scope) + ` AND (EXISTS(SELECT 1 FROM main.ra_private_closure p WHERE
p.kind='series' AND p.id>=` + prefix + `||'"' AND p.id<` + prefix + `||'#' AND (` + candidateRootConstraintSQL(scope, "p") +
		`)) OR EXISTS(SELECT 1 FROM main.resource_access_series_unknown u WHERE u.series=def.name))`
}
