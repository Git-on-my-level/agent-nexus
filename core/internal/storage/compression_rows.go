package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	table, key, payload, decoded string
}

// The digest primary key is stable in the WITHOUT ROWID atom table. Artifacts
// also use their declared primary key so VACUUM INTO cannot invalidate a cursor.
var compressionTables = []compressionTable{
	{"resource_access_atom_bodies", "atom_key", "body", resourceaccess.AtomBodySQL("body", "atom_key")},
	{"artifacts", "id", "content_refs_json", resourceaccess.ManifestSQL("content_refs_json")},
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
	if !cursor.initialized {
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
			if t.key != "atom_key" {
				continue
			}
			key, _ := row.key.([]byte)
			body, err := resourceaccess.DecodeAtomBody(row.raw, key, row.kind)
			if err != nil {
				return nil, false, err
			}
			if !bytes.Equal(body, row.raw) {
				continue
			}
		}
		row.packed, err = storagecodec.PackRow(row.raw, storagecodec.On)
		if err != nil {
			return nil, false, err
		}
	}
	done := len(batch) < compressionRowLimit && !capped
	return batch, done, nil
}

func compressRows(ctx context.Context, db *sql.DB, table compressionTable) (CompressionProgress, error) {
	progress := CompressionProgress{Class: table.table}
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
	for _, row := range batch {
		if progress.Visited != 0 && time.Since(writeStarted) >= compressionWriteBudget {
			done = false
			break
		}
		if err := ctx.Err(); err != nil {
			return progress, err
		}
		key = row.key
		progress.Visited++
		if row.packed == nil {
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
		rewritten, err := rewriteCompressedRow(ctx, update, verify, row)
		if err != nil {
			return progress, fmt.Errorf("rewrite storage compression for %s: %w", table.table, err)
		}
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
	return progress, nil
}

func (t compressionTable) prepareRewrite(ctx context.Context, tx *sql.Tx) (*sql.Stmt, *sql.Stmt, error) {
	where := " WHERE " + t.key + "=?"
	// Compare the original bytes and storage class. A normal writer can
	// replace or remove the row between planning and obtaining the lock.
	q := "UPDATE " + t.table + " SET " + t.payload + "=?" + where + " AND typeof(" + t.payload + ")=? AND CAST(" + t.payload + " AS BLOB)=?"
	update, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	verify, err := tx.PrepareContext(ctx, "SELECT CAST("+t.decoded+" AS BLOB) FROM "+t.table+where)
	if err != nil {
		update.Close()
		return nil, nil, err
	}
	return update, verify, nil
}

func rewriteCompressedRow(ctx context.Context, update, verify *sql.Stmt, row compressionRow) (bool, error) {
	result, err := update.ExecContext(ctx, row.packed, row.key, row.kind, row.raw)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	var decoded []byte
	if err := verify.QueryRowContext(ctx, row.key).Scan(&decoded); err != nil {
		return false, err
	}
	if !bytes.Equal(decoded, row.raw) {
		return false, errors.New("decoded bytes differ")
	}
	return true, nil
}

func StorageCompressionStatus(ctx context.Context, db *sql.DB) ([]CompressionProgress, error) {
	var status []CompressionProgress
	for _, table := range compressionTables {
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
