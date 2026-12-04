package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"agent-nexus-core/internal/sqliteutil"
)

const (
	privateAccessOfflineMaxRows = 2048
	privateAccessOfflineBudget  = 250 * time.Millisecond
	privateAccessOfflineBusy    = 50 * time.Millisecond
)

// MaintainPrivateAccessBatch performs a single bounded build or scan chunk.
// It holds the same writer reservation for the rows and their durable cursor.
func (w *Workspace) MaintainPrivateAccessBatch(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	var pending bool
	if err := w.db.QueryRowContext(ctx, `SELECT CASE WHEN EXISTS(SELECT 1 FROM ra_private_pending_scan) THEN 1
WHEN enabled THEN (`+missingPrivateAccessPMMatcher+`) ELSE 0 END
FROM ra_private_independent WHERE singleton=1`).Scan(&pending); err != nil || !pending {
		return err == nil, err
	}
	if w.offline {
		return w.privateAccessScanBatch.runWithCeiling(ctx, privateAccessOfflineMaxRows, privateAccessOfflineMaxRows,
			privateAccessOfflineBudget, w.maintainPrivateAccessScan)
	}
	return w.privateAccessScanBatch.runFor(ctx, privateAccessChunk, privateAccessWorkBudget, w.maintainPrivateAccessScan)
}

func (w *Workspace) beginPrivateAccessBatch(ctx context.Context) (*sql.Tx, func(), error) {
	if w.offline {
		return sqliteutil.BeginMaintenanceChunkWithBusyWait(ctx, w.db, privateAccessOfflineBusy)
	}
	return sqliteutil.BeginMaintenanceChunk(ctx, w.db)
}

func (w *Workspace) maintainPrivateAccessScan(ctx context.Context, limit int) (bool, error) {
	tx, cleanup, err := w.beginPrivateAccessBatch(ctx)
	if err != nil {
		return false, err
	}
	defer cleanup()
	var independent bool
	if err := tx.QueryRowContext(ctx, `SELECT enabled FROM ra_private_independent WHERE singleton=1`).Scan(&independent); err != nil {
		return false, err
	}
	if independent {
		hasPM, err := ensurePrivateAccessPM(ctx, tx)
		if err != nil {
			return false, err
		}
		done, err := scanPrivateAccessIndependent(ctx, tx, limit, hasPM)
		if err != nil {
			return false, err
		}
		return done, tx.Commit()
	}
	var phase int
	var cursor [4]any
	err = tx.QueryRowContext(ctx, `SELECT phase,last_kind,last_id,last_unconditional,last_owner FROM ra_private_pending_scan`).
		Scan(&phase, &cursor[0], &cursor[1], &cursor[2], &cursor[3])
	switch {
	case err == sql.ErrNoRows:
		return true, nil
	case err != nil:
		return false, err
	case phase < 0:
		return false, fmt.Errorf("invalid private access build phase %d", phase)
	case phase == len(privateAccessSeedTables):
		done, err := scanPrivateAccessPage(ctx, tx, limit)
		if err != nil {
			return false, err
		}
		return done, tx.Commit()
	case phase > len(privateAccessSeedTables):
		return false, fmt.Errorf("invalid private access scan phase %d", phase)
	}
	if err := seedPrivateAccessPage(ctx, tx, phase, cursor, limit); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

var privateAccessSeedTables = []struct{ source, destination, where string }{
	{"resource_access_admission_roots", "ra_private_roots", "true"},
	{"resource_access_admission_owners", "ra_private_closure", "ledger=2"},
}

func seedPrivateAccessPage(ctx context.Context, tx *sql.Tx, phase int, cursor [4]any, limit int) error {
	table := privateAccessSeedTables[phase]
	const columns = "kind,id,unconditional,owner"
	const key = "(" + columns + ")"
	where := " WHERE " + table.where
	var args []any
	if cursor[0] != nil {
		where += " AND " + key + ">(?,?,?,?)"
		args = append(args, cursor[:]...)
	}
	query := `SELECT ` + columns + ` FROM (SELECT ` + columns + ` FROM ` + table.source + where +
		` ORDER BY ` + columns + ` LIMIT ?) ORDER BY ` + strings.ReplaceAll(columns, ",", " DESC,") + ` DESC LIMIT 1`
	var upper [4]any
	err := tx.QueryRowContext(ctx, query, append(args, limit)...).Scan(&upper[0], &upper[1], &upper[2], &upper[3])
	if err == sql.ErrNoRows {
		_, err = tx.ExecContext(ctx, `UPDATE ra_private_pending_scan SET phase=phase+1,batches_completed=batches_completed+1,last_kind=NULL,last_id=NULL,last_unconditional=NULL,last_owner=NULL`)
		return err
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO `+table.destination+` SELECT `+columns+` FROM `+table.source+where+
		" AND "+key+"<=(?,?,?,?) ON CONFLICT DO NOTHING", append(args, upper[:]...)...); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE ra_private_pending_scan SET batches_completed=batches_completed+1,last_kind=?,last_id=?,last_unconditional=?,last_owner=?`, upper[:]...)
	return err
}
