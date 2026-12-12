package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"agent-nexus-core/internal/loopstats"
	"agent-nexus-core/internal/sqliteutil"
)

const admissionLedger1Batch = 1500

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

// The job cursor and each batch of writes commit together. Writer admission
// yields immediately under contention and shutdown waits for the current
// bounded chunk to commit or roll back.
func maintainAdmissionLedger1Batch(ctx context.Context, db *sql.DB) (bool, error) {
	ctx, finish := loopstats.Start(ctx, "admission_ledger1_retirement")
	defer finish()
	// The journal-177 drop retires the ledger this job thins (and its state
	// table with it); from the first retirement phase there is nothing left
	// to drain, matching the compact and stable access maintainers.
	if phase, err := readPrivateAccessRetirementPhase(ctx, db); err != nil || phase != "" {
		return err == nil, err
	}
	active, err := sqliteTableExists(ctx, db, admissionLedger1State)
	if err != nil || !active {
		return !active, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	ctx = context.WithoutCancel(ctx)
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, db)
	if err != nil {
		return false, err
	}
	defer cleanup()
	active, err = sqliteTableExists(ctx, tx, admissionLedger1State)
	if err != nil || !active {
		return !active, err
	}

	var phase int
	var cursor [8]any
	if err := tx.QueryRowContext(ctx, `SELECT phase,k1,k2,k3,k4,k5,k6,k7,k8 FROM `+admissionLedger1State).
		Scan(&phase, &cursor[0], &cursor[1], &cursor[2], &cursor[3], &cursor[4], &cursor[5], &cursor[6], &cursor[7]); err != nil {
		return false, err
	}
	var n int64
	done := phase == len(admissionLedger1Tables)+1
	switch {
	case phase >= 0 && phase < len(admissionLedger1Tables):
		n, err = deleteAdmissionLedger1Batch(ctx, tx, admissionLedger1Tables[phase], cursor)
	case phase == len(admissionLedger1Tables):
		n, err = restoreHistoricalCompactAdmissionLinks(ctx, tx, cursor[0])
	case done:
		_, err = tx.ExecContext(ctx, `DROP TABLE `+admissionLedger1State)
	default:
		err = errors.New("invalid admission ledger retirement phase")
	}
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	loopstats.Rows(ctx, int(n))
	return done, nil
}

// RunAdmissionLedger1Maintenance drains the projection while the workspace is
// serving and exits on completion or shutdown.
func RunAdmissionLedger1Maintenance(ctx context.Context, db *sql.DB, onError func()) {
	delay := time.Second
	for compactMigrationWait(ctx, delay) {
		batchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		done, err := maintainAdmissionLedger1Batch(batchCtx, db)
		cancel()
		if err == nil {
			if done {
				return
			}
			delay = 50 * time.Millisecond
		} else if compactMigrationRetryable(err) {
			delay = 250 * time.Millisecond
		} else {
			if ctx.Err() == nil && onError != nil {
				onError()
			}
			delay = time.Minute
		}
	}
}

func deleteAdmissionLedger1Batch(ctx context.Context, tx *sql.Tx, table admissionLedger1Table, cursor [8]any) (int64, error) {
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
		return 0, advanceAdmissionLedger1Phase(ctx, tx)
	}
	if err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `DELETE`+from+where+` AND `+key+`<=`+params+` AND (`+table.retired+`)`, append(args, upper[:len(keys)]...)...)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE `+admissionLedger1State+` SET k1=?,k2=?,k3=?,k4=?,k5=?,k6=?,k7=?,k8=?`, upper[:]...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func advanceAdmissionLedger1Phase(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE `+admissionLedger1State+` SET phase=phase+1,k1=NULL,k2=NULL,k3=NULL,k4=NULL,k5=NULL,k6=NULL,k7=NULL,k8=NULL`)
	return err
}

// Migration 150 can discover additional historical wakeup keys while
// rebuilding compact links with admission_key_insert temporarily absent.
// Fill in these contributions only where compact already has the same graph
// edge through another key. This changes counts without creating new paths.
func restoreHistoricalCompactAdmissionLinks(ctx context.Context, tx *sql.Tx, cursor any) (int64, error) {
	var after sql.NullInt64
	if cursor == nil {
		var historicalKeys bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resource_access_admission_keys WHERE origin='historical_wakeup')`).Scan(&historicalKeys); err != nil {
			return 0, err
		}
		if !historicalKeys {
			return 0, advanceAdmissionLedger1Phase(ctx, tx)
		}
	} else {
		edgeID, ok := cursor.(int64)
		if !ok {
			return 0, errors.New("invalid historical compact admission cursor")
		}
		after = sql.NullInt64{Int64: edgeID, Valid: true}
	}
	upper, err := historicalAdmissionEdgeBatchMax(ctx, tx, after)
	if err != nil {
		return 0, err
	}
	if !upper.Valid {
		return 0, advanceAdmissionLedger1Phase(ctx, tx)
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
	result, err := tx.ExecContext(ctx, q+" ON CONFLICT DO NOTHING", args...)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE `+admissionLedger1State+` SET k1=?`, upper.Int64)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func historicalAdmissionEdgeBatchMax(ctx context.Context, tx *sql.Tx, after sql.NullInt64) (sql.NullInt64, error) {
	query := `SELECT max(edge_id) FROM (SELECT edge_id FROM resource_access_compact_edges`
	var args []any
	if after.Valid {
		query += ` WHERE edge_id>?`
		args = append(args, after.Int64)
	}
	query += ` ORDER BY edge_id LIMIT ?)`
	var upper sql.NullInt64
	err := tx.QueryRowContext(ctx, query, append(args, admissionLedger1Batch)...).Scan(&upper)
	return upper, err
}
