package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math"
	"strings"
)

func verifyPrivateAccessBackupSnapshot(ctx context.Context, live *sql.Tx, path string) (string, error) {
	archived, err := openImmutablePrivateAccessDB(path)
	if err != nil {
		return "", err
	}
	defer archived.Close()
	backup, err := archived.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer backup.Rollback()
	got, err := privateAccessSnapshotDigest(ctx, backup)
	if err != nil {
		return "", fmt.Errorf("read backup workspace snapshot: %w", err)
	}
	if live == nil {
		return got, nil
	}
	want, err := privateAccessSnapshotDigest(ctx, live)
	if err != nil {
		return "", fmt.Errorf("read live workspace snapshot: %w", err)
	}
	if got != want {
		return "", errors.New("backup does not match the live workspace snapshot; stop writers and back up the current state")
	}
	return got, nil
}

// Compare the real migration ledgers and schema definitions. The SQLite
// schema cookie is connection-local cache invalidation metadata and can be
// rewritten by SQLite's online backup API. Include every ordinary and FTS
// backing table, so a same-count edit also invalidates the backup. The
// recovery evidence table is excluded: recording a pin must not invalidate
// the bundle it describes, and a restored copy keeps any earlier evidence.
func privateAccessSnapshotDigest(ctx context.Context, tx *sql.Tx) (string, error) {
	h := sha256.New()
	if err := hashPrivateAccessRows(ctx, tx, h,
		`SELECT type,name,tbl_name,sql FROM sqlite_schema WHERE tbl_name<>'`+recoveryEvidenceTable+`' ORDER BY type,name`); err != nil {
		return "", err
	}
	if err := hashPrivateAccessRows(ctx, tx, h, `PRAGMA user_version`); err != nil {
		return "", err
	}
	rows, err := tx.QueryContext(ctx, `SELECT name,wr FROM pragma_table_list
WHERE schema='main' AND type IN ('table','shadow') AND name NOT IN ('sqlite_schema','sqlite_temp_schema',?)
ORDER BY name`, recoveryEvidenceTable)
	if err != nil {
		return "", err
	}
	type table struct {
		name         string
		withoutRowID bool
	}
	var tables []table
	for rows.Next() {
		var t table
		if err := rows.Scan(&t.name, &t.withoutRowID); err != nil {
			rows.Close()
			return "", err
		}
		tables = append(tables, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return "", err
	}
	for _, table := range tables {
		order, err := privateAccessTableOrder(ctx, tx, table.name, table.withoutRowID)
		if err != nil {
			return "", err
		}
		writePrivateAccessHashValue(h, 't', []byte(table.name))
		if err := hashPrivateAccessRows(ctx, tx, h, "SELECT * FROM "+quoteSQLiteIdent(table.name)+" ORDER BY "+order); err != nil {
			return "", fmt.Errorf("hash %s: %w", table.name, err)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func privateAccessTableOrder(ctx context.Context, tx *sql.Tx, table string, withoutRowID bool) (string, error) {
	if !withoutRowID {
		return "rowid", nil
	}
	var order string
	err := tx.QueryRowContext(ctx, `SELECT group_concat(quoted,',') FROM
(SELECT '"'||replace(name,'"','""')||'"' AS quoted FROM pragma_table_info(?) WHERE pk>0 ORDER BY pk)`, table).Scan(&order)
	return order, err
}

func hashPrivateAccessRows(ctx context.Context, tx *sql.Tx, h hash.Hash, query string) error {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	writePrivateAccessHashValue(h, 'c', []byte(strings.Join(columns, "\x00")))
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	var n int64
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		for _, value := range values {
			var fixed [8]byte
			switch v := value.(type) {
			case nil:
				writePrivateAccessHashValue(h, 'n', nil)
			case int64:
				binary.LittleEndian.PutUint64(fixed[:], uint64(v))
				writePrivateAccessHashValue(h, 'i', fixed[:])
			case float64:
				binary.LittleEndian.PutUint64(fixed[:], math.Float64bits(v))
				writePrivateAccessHashValue(h, 'f', fixed[:])
			case string:
				writePrivateAccessHashValue(h, 's', []byte(v))
			case []byte:
				writePrivateAccessHashValue(h, 'b', v)
			default:
				return fmt.Errorf("unsupported SQLite snapshot value %T", v)
			}
		}
		n++
	}
	var count [8]byte
	binary.LittleEndian.PutUint64(count[:], uint64(n))
	writePrivateAccessHashValue(h, 'r', count[:])
	return rows.Err()
}

func writePrivateAccessHashValue(h hash.Hash, kind byte, value []byte) {
	var header [9]byte
	header[0] = kind
	binary.LittleEndian.PutUint64(header[1:], uint64(len(value)))
	_, _ = h.Write(header[:])
	_, _ = h.Write(value)
}
