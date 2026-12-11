package resourceaccess

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func maintenanceTestDB(t *testing.T) (*DB, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "m.db")
	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_txlock=immediate&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { raw.Close() })
	if _, err = raw.Exec(`CREATE TABLE t(v INTEGER)`); err != nil {
		t.Fatal(err)
	}
	return NewDB(raw), raw
}

func TestReadTransactionIsOneSnapshotAndRejectsWrites(t *testing.T) {
	db, raw := maintenanceTestDB(t)
	ctx := context.Background()
	if _, err := raw.Exec(`INSERT INTO t VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	err := db.ReadTransaction(ctx, func(ctx context.Context, tx *Tx) error {
		var before int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM t`).Scan(&before); err != nil {
			return err
		}
		if _, err := raw.Exec(`INSERT INTO t VALUES(2)`); err != nil {
			return err
		}
		var after int
		// Database-level reads bound to ctx share the snapshot.
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM t`).Scan(&after); err != nil {
			return err
		}
		if before != 1 || after != 1 {
			t.Fatalf("snapshot moved: %d -> %d", before, after)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO t VALUES(3)`); !errors.Is(err, ErrReadOnlyTransaction) {
			t.Fatalf("write through read transaction: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMaintenanceWriteTransactionYieldsToHeldWriter(t *testing.T) {
	db, raw := maintenanceTestDB(t)
	ctx := context.Background()
	holder, err := raw.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = holder.Exec(`INSERT INTO t VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	err = db.MaintenanceWriteTransaction(ctx, 20*time.Millisecond, func(ctx context.Context, tx *Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO t VALUES(2)`)
		return err
	})
	if err == nil {
		t.Fatal("maintenance write did not yield to the held writer")
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatal("maintenance write waited on the serving busy timeout", elapsed)
	}
	if err = holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	// Nested calls become savepoints; the outer commit publishes both.
	err = db.MaintenanceWriteTransaction(ctx, 20*time.Millisecond, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO t VALUES(3)`); err != nil {
			return err
		}
		return db.MaintenanceWriteTransaction(ctx, 20*time.Millisecond, func(ctx context.Context, tx *Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO t VALUES(4)`)
			return err
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err = raw.QueryRow(`SELECT COUNT(*) FROM t`).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
