package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/sqliteutil"
	"agent-nexus-core/internal/storagecodec"
)

const (
	compressionRowLimit    = 200
	compressionByteLimit   = 4 << 20
	compressionTickBudget  = 2 * time.Second
	compressionWriteBudget = 50 * time.Millisecond
	compressionPause       = 100 * time.Millisecond
)

type compressionTable struct {
	table, key, payload string
}

// The digest primary key is stable in the WITHOUT ROWID atom table. Artifacts
// also use their declared primary key so VACUUM INTO cannot invalidate a cursor.
var artifactManifestCompression = compressionTable{"artifacts", "id", "content_refs_json"}

var compressionTables = []compressionTable{
	{"resource_access_atom_bodies", "atom_key", "body"},
	artifactManifestCompression,
}

func activeCompressionTables(ctx context.Context, db *sql.DB) ([]compressionTable, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	retired, err := verifyCompactionRetirement(ctx, tx)
	if err != nil {
		return nil, err
	}
	if retired {
		return []compressionTable{artifactManifestCompression}, nil
	}
	return compressionTables, nil
}

type CompressionProgress struct {
	Class                                       string
	Done                                        bool
	Visited, Rewritten, BytesBefore, BytesAfter int64
	// Remaining is exact through the next batch. A capped result indicates
	// at least this many rows remain; no diagnostics query scans the table.
	Remaining       int
	RemainingCapped bool
}

type compressionCursor struct {
	key, ceiling      any
	initialized, done bool
}

func readCompressionCursor(ctx context.Context, db *sql.DB, table compressionTable) (compressionCursor, error) {
	var cursor compressionCursor
	err := db.QueryRowContext(ctx, `SELECT cursor,ceiling,initialized,done FROM storage_compression_state WHERE class=?`, table.table).
		Scan(&cursor.key, &cursor.ceiling, &cursor.initialized, &cursor.done)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return cursor, err
	}
	if !cursor.initialized && !cursor.done {
		err = db.QueryRowContext(ctx, "SELECT max("+table.key+") FROM "+table.table).Scan(&cursor.ceiling)
	}
	return cursor, err
}

func (t compressionTable) page(cursor compressionCursor) (string, []any) {
	q := " FROM " + t.table + " WHERE " + t.key + "<=?"
	args := []any{cursor.ceiling}
	if cursor.key != nil {
		q += " AND " + t.key + ">?"
		args = append(args, cursor.key)
	}
	return q + " ORDER BY " + t.key + " LIMIT ?", append(args, compressionRowLimit)
}

type compressionRow struct {
	key         any
	kind        string
	raw, packed []byte
	rejected    error
}

func (t compressionTable) plan(ctx context.Context, db *sql.DB, cursor compressionCursor) ([]compressionRow, bool, error) {
	q, args := t.page(cursor)
	payload := "CAST(" + t.payload + " AS BLOB)"
	safePayload := fmt.Sprintf("CASE WHEN length(%s)<=%d THEN %s END", payload, storagecodec.MaxRowBytes, payload)
	rows, err := db.QueryContext(ctx, "SELECT "+t.key+",typeof("+t.payload+"),"+safePayload+q, args...)
	if err != nil {
		return nil, false, err
	}
	var batch []compressionRow
	var readBytes int
	var capped bool
	for rows.Next() {
		var row compressionRow
		if err := rows.Scan(&row.key, &row.kind, &row.raw); err != nil {
			rows.Close()
			return nil, false, err
		}
		readBytes += len(row.raw)
		if len(batch) != 0 && readBytes > compressionByteLimit {
			capped = true
			break
		}
		batch = append(batch, row)
		if readBytes >= compressionByteLimit {
			capped = true
			break
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, false, err
	}
	// Release the read snapshot before running zstd or waiting for a writer.
	for i := range batch {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		row := &batch[i]
		if row.kind != "text" && row.kind != "blob" {
			continue
		}
		if storagecodec.IsPackedRow(row.raw, row.kind) {
			body, err := t.decode(row.raw, row.kind, row.key)
			if err != nil {
				row.rejected = err
				break
			}
			if !bytes.Equal(body, row.raw) {
				continue
			}
		}
		row.packed, row.rejected = storagecodec.PackRow(row.raw, storagecodec.On)
		if row.rejected != nil {
			break
		}
	}
	done := len(batch) < compressionRowLimit && !capped
	return batch, done, nil
}

func compressRows(ctx context.Context, db *sql.DB, table compressionTable) (CompressionProgress, error) {
	progress := CompressionProgress{Class: table.table}
	mode, err := storagecodec.Environment()
	if err != nil || mode != storagecodec.On {
		return progress, err
	}
	cursor, err := readCompressionCursor(ctx, db, table)
	if err != nil || cursor.done {
		progress.Done = cursor.done
		return progress, err
	}
	batch, done, err := table.plan(ctx, db, cursor)
	if err != nil {
		return progress, err
	}
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, db)
	if err != nil {
		return progress, err
	}
	defer cleanup()
	if _, err = tx.ExecContext(ctx, `INSERT INTO storage_compression_state(class) VALUES(?) ON CONFLICT DO NOTHING`, table.table); err != nil {
		return progress, err
	}
	var current bool
	if err = tx.QueryRowContext(ctx, `SELECT cursor IS ? AND initialized=? AND done=0
		FROM storage_compression_state WHERE class=?`, cursor.key, cursor.initialized, table.table).Scan(&current); err != nil || !current {
		return progress, err
	}
	writeStarted := time.Now()
	var key = cursor.key
	var update, verify *sql.Stmt
	var badRow *compressionRow
	for i := range batch {
		row := &batch[i]
		if progress.Visited != 0 && time.Since(writeStarted) >= compressionWriteBudget {
			done = false
			break
		}
		if err := ctx.Err(); err != nil {
			return progress, err
		}
		if row.rejected != nil {
			badRow = row
			done = false
			break
		}
		if row.packed == nil {
			key = row.key
			progress.Visited++
			continue
		}
		if update == nil {
			update, verify, err = table.prepareRewrite(ctx, tx)
			if err != nil {
				return progress, err
			}
			defer update.Close()
			defer verify.Close()
		}
		rewritten, err := table.rewriteRow(ctx, tx, update, verify, *row)
		var rejected *compressionRowRejection
		if errors.As(err, &rejected) {
			row.rejected = rejected
			badRow = row
			done = false
			break
		}
		if err != nil {
			return progress, fmt.Errorf("rewrite storage compression for %s: %w", table.table, err)
		}
		key = row.key
		progress.Visited++
		if rewritten {
			progress.Rewritten++
			progress.BytesBefore += int64(len(row.raw))
			progress.BytesAfter += int64(len(row.packed))
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE storage_compression_state SET cursor=?,ceiling=?,initialized=1,done=?,
		visited=visited+?,rewritten=rewritten+?,bytes_before=bytes_before+?,bytes_after=bytes_after+? WHERE class=?`,
		key, cursor.ceiling, done, progress.Visited, progress.Rewritten, progress.BytesBefore, progress.BytesAfter, table.table)
	if err != nil {
		return progress, err
	}
	if err := tx.Commit(); err != nil {
		return progress, err
	}
	progress.Done = done
	if badRow != nil {
		cleanup()
		advanced, err := table.quarantine(ctx, db, key, *badRow)
		if err != nil {
			return progress, err
		}
		if advanced {
			progress.Visited++
		}
	}
	return progress, nil
}

func (t compressionTable) prepareRewrite(ctx context.Context, tx *sql.Tx) (*sql.Stmt, *sql.Stmt, error) {
	where := " WHERE " + t.key + "=?"
	// Compare the original bytes and storage class. A normal writer can
	// replace or remove the row between planning and obtaining the lock.
	q := "UPDATE " + t.table + " SET " + t.payload + "=?" + where + t.unchangedPayload()
	update, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	verify, err := tx.PrepareContext(ctx, "SELECT typeof("+t.payload+"),CAST("+t.payload+" AS BLOB) FROM "+t.table+where)
	if err != nil {
		update.Close()
		return nil, nil, err
	}
	return update, verify, nil
}

func (t compressionTable) unchangedPayload() string {
	return " AND typeof(" + t.payload + ")=? AND CAST(" + t.payload + " AS BLOB)=?"
}

func (t compressionTable) decode(raw []byte, kind string, key any) ([]byte, error) {
	if t.key == "atom_key" {
		digest, _ := key.([]byte)
		return resourceaccess.DecodeAtomBody(raw, digest, kind)
	}
	return storagecodec.DecodeRow(raw, kind)
}

type compressionRowRejection struct{ reason error }

func (e *compressionRowRejection) Error() string { return e.reason.Error() }

func (t compressionTable) rewriteRow(ctx context.Context, tx *sql.Tx, update, verify *sql.Stmt, row compressionRow) (bool, error) {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT compression_row"); err != nil {
		return false, err
	}
	rewritten, err := t.updateAndVerifyRow(ctx, update, verify, row)
	var rejected *compressionRowRejection
	if err != nil {
		if !errors.As(err, &rejected) {
			return false, err
		}
		if _, rollbackErr := tx.ExecContext(ctx, "ROLLBACK TO compression_row"); rollbackErr != nil {
			return false, rollbackErr
		}
	}
	if _, releaseErr := tx.ExecContext(ctx, "RELEASE compression_row"); releaseErr != nil {
		return false, releaseErr
	}
	return rewritten, err
}

func (t compressionTable) updateAndVerifyRow(ctx context.Context, update, verify *sql.Stmt, row compressionRow) (bool, error) {
	result, err := update.ExecContext(ctx, row.packed, row.key, row.kind, row.raw)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	var kind string
	var stored []byte
	err = verify.QueryRowContext(ctx, row.key).Scan(&kind, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return false, &compressionRowRejection{errors.New("updated row is missing")}
	}
	if err != nil {
		return false, err
	}
	decoded, err := t.decode(stored, kind, row.key)
	if err != nil {
		return false, &compressionRowRejection{err}
	}
	if !bytes.Equal(decoded, row.raw) {
		return false, &compressionRowRejection{errors.New("decoded bytes differ")}
	}
	return true, nil
}

func (t compressionTable) quarantine(ctx context.Context, db *sql.DB, previous any, row compressionRow) (bool, error) {
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, db)
	if err != nil {
		return false, err
	}
	defer cleanup()
	// A concurrent writer may have repaired or removed the row. Only advance
	// if both the cursor and the rejected row still match our snapshot.
	q := `UPDATE storage_compression_state SET cursor=?,visited=visited+1
		WHERE class=? AND cursor IS ? AND initialized=1 AND done=0 AND EXISTS(
			SELECT 1 FROM ` + t.table + " WHERE " + t.key + "=?" + t.unchangedPayload() + ")"
	result, err := tx.ExecContext(ctx, q, row.key, t.table, previous, row.key, row.kind, row.raw)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	key := fmt.Sprintf("%q", row.key)
	if digest, ok := row.key.([]byte); ok {
		key = fmt.Sprintf("%x", digest)
	}
	log.Printf("anx-core: storage compression quarantined class=%s key=%s: %v", t.table, key, row.rejected)
	return true, nil
}

// StorageCompressionStatus returns an empty slice when migration 168 is absent.
func StorageCompressionStatus(ctx context.Context, db *sql.DB) ([]CompressionProgress, error) {
	installed, err := sqliteTableExists(ctx, db, "storage_compression_state")
	if err != nil || !installed {
		return nil, err
	}
	tables, err := activeCompressionTables(ctx, db)
	if err != nil {
		return nil, err
	}
	var status []CompressionProgress
	for _, table := range tables {
		progress := CompressionProgress{Class: table.table}
		err := db.QueryRowContext(ctx, `SELECT done,visited,rewritten,bytes_before,bytes_after FROM storage_compression_state WHERE class=?`, table.table).
			Scan(&progress.Done, &progress.Visited, &progress.Rewritten, &progress.BytesBefore, &progress.BytesAfter)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if !progress.Done {
			cursor, err := readCompressionCursor(ctx, db, table)
			if err != nil {
				return nil, err
			}
			q, args := table.page(cursor)
			args[len(args)-1] = compressionRowLimit + 1
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM (SELECT "+table.key+q+")", args...).Scan(&progress.Remaining); err != nil {
				return nil, err
			}
			progress.RemainingCapped = progress.Remaining > compressionRowLimit
		}
		status = append(status, progress)
	}
	blobProgress, err := localBlobCompressionStatus(ctx, db)
	return append(status, blobProgress), err
}
