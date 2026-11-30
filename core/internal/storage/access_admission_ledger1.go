package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	admissionLedger1Version = 163
	admissionLedger1Batch   = 5000
	admissionLedger1State   = "resource_access_admission_ledger1_retirement"
)

type admissionLedger1Table struct {
	name, key, retired, partition string
}

var admissionLedger1Tables = []admissionLedger1Table{
	{"resource_access_admission_links", "origin,origin_id,via_id,parent_kind,parent_id,child_kind,child_id,ledger", "origin='exact' OR ledger=1", ""},
	{"resource_access_admission_graph", "child_kind,child_id,ledger,parent_kind,parent_id", "ledger=1", ""},
	{"resource_access_admission_reach", "ledger,kind,id,root_kind,root_id", "ledger=1", "ledger=1"},
	{"resource_access_admission_owners", "ledger,kind,id,unconditional,owner", "ledger=1", "ledger=1"},
	{"work_lifecycle_positions", "ledger,id", "ledger=1", "ledger=1"},
	{"resource_access_admission_rebuild", "ledger,kind,id", "ledger=1", "ledger=1"},
}

// Each deletion commits with its upper PK bound. Startup holds the workspace
// lease while this migration runs, including between commits. Removing the
// exact triggers in the first chunk also makes the old 150 verifier refuse
// to open this schema, even while 163 is still unrecorded.
func retireAdmissionLedger1Chunk(ctx context.Context, tx *sql.Tx) (bool, error) {
	active, err := sqliteTableExists(ctx, tx, admissionLedger1State)
	if err != nil {
		return false, err
	}
	if !active {
		return false, prepareAdmissionLedger1Retirement(ctx, tx)
	}
	var phase int
	var cursor [8]any
	if err := tx.QueryRowContext(ctx, `SELECT phase,k1,k2,k3,k4,k5,k6,k7,k8 FROM `+admissionLedger1State).
		Scan(&phase, &cursor[0], &cursor[1], &cursor[2], &cursor[3], &cursor[4], &cursor[5], &cursor[6], &cursor[7]); err != nil {
		return false, err
	}
	if phase == len(admissionLedger1Tables) {
		return false, restoreHistoricalCompactAdmissionLinks(ctx, tx, cursor[0])
	}
	if phase == len(admissionLedger1Tables)+1 {
		return true, finishAdmissionLedger1Retirement(ctx, tx)
	}
	if phase < 0 || phase > len(admissionLedger1Tables) {
		return false, fmt.Errorf("unknown admission ledger 1 retirement phase %d", phase)
	}
	return false, deleteAdmissionLedger1Batch(ctx, tx, admissionLedger1Tables[phase], cursor)
}

func deleteAdmissionLedger1Batch(ctx context.Context, tx *sql.Tx, table admissionLedger1Table, cursor [8]any) error {
	keys := strings.Split(table.key, ",")
	key := "(" + table.key + ")"
	params := "(" + strings.Repeat("?,", len(keys)-1) + "?)"
	where := " WHERE true"
	if table.partition != "" {
		where += " AND " + table.partition
	}
	var args []any
	if cursor[0] != nil {
		where += " AND " + key + ">" + params
		args = cursor[:len(keys)]
	}
	// Bound the scan by visited PKs, even when the retired ledger is sparse
	// and absent from the leading PK columns. Preserve SQLite value types in
	// the cursor, including legacy BLOB ids and numeric owners.
	reverseOrder := strings.Join(keys, " DESC,") + " DESC"
	from := " FROM " + table.name
	page := `SELECT ` + table.key + ` FROM (SELECT ` + table.key + from + where + ` ORDER BY ` + table.key + ` LIMIT ?) ORDER BY ` + reverseOrder + ` LIMIT 1`
	var upper [8]any
	dest := make([]any, len(keys))
	for i := range dest {
		dest[i] = &upper[i]
	}
	err := tx.QueryRowContext(ctx, page, append(args, admissionLedger1Batch)...).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return advanceAdmissionLedger1Phase(ctx, tx)
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE`+from+where+` AND `+key+`<=`+params+` AND (`+table.retired+`)`, append(args, upper[:len(keys)]...)...); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE `+admissionLedger1State+` SET k1=?,k2=?,k3=?,k4=?,k5=?,k6=?,k7=?,k8=?`, upper[:]...)
	return err
}

func advanceAdmissionLedger1Phase(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE `+admissionLedger1State+` SET phase=phase+1,k1=NULL,k2=NULL,k3=NULL,k4=NULL,k5=NULL,k6=NULL,k7=NULL,k8=NULL`)
	return err
}

// Migration 150 can discover additional historical wakeup keys while
// rebuilding compact links with admission_key_insert temporarily absent.
// Fill in these contributions only where compact already has the same graph
// edge through another key. This changes counts without creating new paths.
func restoreHistoricalCompactAdmissionLinks(ctx context.Context, tx *sql.Tx, cursor any) error {
	var after sql.NullInt64
	if cursor == nil {
		var historicalKeys bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resource_access_admission_keys WHERE origin='historical_wakeup')`).Scan(&historicalKeys); err != nil {
			return err
		}
		if !historicalKeys {
			return advanceAdmissionLedger1Phase(ctx, tx)
		}
	} else {
		edgeID, ok := cursor.(int64)
		if !ok {
			return errors.New("invalid historical compact admission cursor")
		}
		after = sql.NullInt64{Int64: edgeID, Valid: true}
	}
	upper, err := retireBatchMax(ctx, tx, "resource_access_compact_edges", "edge_id", after)
	if err != nil {
		return err
	}
	if !upper.Valid {
		return advanceAdmissionLedger1Phase(ctx, tx)
	}
	q := `INSERT INTO resource_access_admission_links
SELECT 'compact',` + compactAdmissionLinkValues + `,2
FROM resource_access_compact_edges c
CROSS JOIN resource_access_edges e ON e.rowid=c.edge_id
CROSS JOIN resource_access_admission_keys k ON k.atom=c.target_key
WHERE c.edge_id<=? AND k.origin='historical_wakeup' AND ` + compactAdmissionLinkAllowed + `
AND EXISTS(SELECT 1 FROM resource_access_admission_graph g WHERE
	g.child_kind=e.source_kind AND g.child_id=e.source_id AND g.ledger=2
	AND g.parent_kind=k.kind AND g.parent_id=k.id)`
	args := []any{upper.Int64}
	if after.Valid {
		q += " AND c.edge_id>?"
		args = append(args, after.Int64)
	}
	if _, err := tx.ExecContext(ctx, q+" ON CONFLICT DO NOTHING", args...); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE `+admissionLedger1State+` SET k1=?`, upper.Int64)
	return err
}

func prepareAdmissionLedger1Retirement(ctx context.Context, tx *sql.Tx) error {
	// Keep the legacy migration definitions intact. Replace only the relevant
	// installed programs, preserving update guards and unrelated link origins.
	// The key-delete predicate still matches the existing partial via index.
	for _, op := range []string{"insert", "update", "delete"} {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER admission_exact_`+op); err != nil {
			return err
		}
	}
	for _, name := range []string{"admission_key_insert", "admission_compact_source_insert", "admission_compact_source_update", "admission_compact_source_delete"} {
		var program string
		if err := tx.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='trigger' AND name=?`, name).Scan(&program); err != nil {
			return err
		}
		const exactInsert = "INSERT OR IGNORE INTO resource_access_admission_links(origin,origin_id,via_id,parent_kind,parent_id,child_kind,child_id,ledger) SELECT 'exact',"
		if name != "admission_compact_source_delete" {
			before, body, found := strings.Cut(program, exactInsert)
			_, after, ended := strings.Cut(body, "; ")
			if !found || !ended {
				return fmt.Errorf("exact insert missing from %s", name)
			}
			program = before + after
		}
		program = strings.ReplaceAll(program, "origin IN ('exact','compact')", "origin='compact'")
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER `+name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, program); err != nil {
			return err
		}
	}

	// Bypass graph/reach/owner cascades for bulk deletion. Store the final
	// programs durably so a restart can restore them without a table rebuild.
	// Leave graph spelling cleanup in place because spellings span ledgers.
	rows, err := tx.QueryContext(ctx, `SELECT name,sql FROM sqlite_schema WHERE type='trigger' AND (
		name IN ('admission_graph_delete','admission_owner_reach_delete','admission_work_lifecycle_owner_delete')
		OR (name GLOB 'admission_*' AND instr(sql,'json_each(''[-1,1,2]'')')>0)) ORDER BY rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var names, programs []string
	for rows.Next() {
		var name, program string
		if err := rows.Scan(&name, &program); err != nil {
			return err
		}
		names = append(names, name)
		program = strings.ReplaceAll(program, "json_each('[-1,1,2]')", "json_each('[-1,2]')")
		program = strings.ReplaceAll(program, "WHERE ledger=1 AND kind=NEW.kind", "WHERE ledger=2 AND kind=NEW.kind")
		programs = append(programs, program)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, name := range names {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER "`+strings.ReplaceAll(name, `"`, `""`)+`"`); err != nil {
			return err
		}
	}
	saved, err := json.Marshal(programs)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE `+admissionLedger1State+`(phase INTEGER NOT NULL,k1,k2,k3,k4,k5,k6,k7,k8,triggers TEXT NOT NULL)`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO `+admissionLedger1State+`(phase,triggers) VALUES(0,?)`, string(saved))
	return err
}

func finishAdmissionLedger1Retirement(ctx context.Context, tx *sql.Tx) error {
	var saved string
	if err := tx.QueryRowContext(ctx, `SELECT triggers FROM `+admissionLedger1State).Scan(&saved); err != nil {
		return err
	}
	var programs []string
	if err := json.Unmarshal([]byte(saved), &programs); err != nil {
		return err
	}
	for _, program := range programs {
		if _, err := tx.ExecContext(ctx, program); err != nil {
			return err
		}
	}
	// Full data verification belongs to the final chunk. Verify also runs on
	// every later startup, where only the schema postcondition is needed.
	for _, table := range admissionLedger1Tables {
		var remaining bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table.name+` WHERE `+table.retired+`)`).Scan(&remaining); err != nil {
			return err
		}
		if remaining {
			return fmt.Errorf("retired admission rows remain in %s", table.name)
		}
	}
	matches, err := admissionLedgerMatches(ctx, tx, "compact", 2)
	if err != nil {
		return err
	}
	if !matches {
		return errors.New("compact admission links differ from the compact edge derivation")
	}
	_, err = tx.ExecContext(ctx, `DROP TABLE `+admissionLedger1State)
	return err
}

func verifyAdmissionLedger1Retired(ctx context.Context, tx *sql.Tx) error {
	var incomplete bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=? OR (type='trigger' AND (
		name IN ('admission_exact_insert','admission_exact_update','admission_exact_delete')
		OR (name GLOB 'admission_*' AND (instr(sql,'json_each(''[-1,1,2]'')')>0 OR instr(sql,'SELECT ''exact'',')>0))
	))) OR (SELECT count(*) FROM sqlite_schema WHERE type='trigger' AND name IN (
		'admission_graph_delete','admission_reach_graph_delete','admission_owner_reach_delete','admission_work_lifecycle_owner_delete'
	))<>4`, admissionLedger1State).Scan(&incomplete); err != nil {
		return err
	}
	if incomplete {
		return errors.New("admission ledger 1 retirement incomplete")
	}
	return nil
}
