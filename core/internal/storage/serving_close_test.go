package storage

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCloseServingTruncatesWALWithIdlePeer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	open := func() *sql.DB {
		db, err := sql.Open("sqlite", sqliteDSN(path))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	if _, err := db.ExecContext(ctx, "CREATE TABLE sample(value BLOB)"); err != nil {
		t.Fatal(err)
	}
	peer := open()
	var n int
	if err := peer.QueryRowContext(ctx, "SELECT count(*) FROM sample").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO sample VALUES (zeroblob(65536))"); err != nil {
		t.Fatal(err)
	}
	wal := path + "-wal"
	if st, err := os.Stat(wal); err != nil || st.Size() < 65536 {
		t.Fatalf("expected populated WAL, stat=%v err=%v", st, err)
	}
	ws := &Workspace{db: db}
	if err := ws.CloseServing(ctx); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(wal); err == nil && st.Size() != 0 {
		t.Errorf("WAL still has %d bytes", st.Size())
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := peer.QueryRowContext(ctx, "SELECT length(value) FROM sample").Scan(&n); err != nil || n != 65536 {
		t.Fatalf("checkpointed value length=%d err=%v", n, err)
	}
}

func TestCloseServingReturnsBusyCheckpoint(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.ExecContext(ctx, "CREATE TABLE sample(value BLOB)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO sample VALUES (zeroblob(65536))"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sample").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO sample VALUES (zeroblob(65536))"); err != nil {
		t.Fatal(err)
	}
	ws := &Workspace{db: db}
	err = ws.CloseServing(ctx)
	_ = tx.Rollback()
	if err == nil || !strings.Contains(err.Error(), "checkpoint") {
		t.Fatalf("CloseServing err=%v, want checkpoint failure while a reader is held", err)
	}
}
