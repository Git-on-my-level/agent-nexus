package storage

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/requesttiming"
)

func TestSlowWriteThresholds(t *testing.T) {
	var lines []string
	emit := func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	ctx := requesttiming.WithOp(context.Background(), "test")
	logSlowWrite(ctx, time.Second, 250*time.Millisecond, "commit", emit)
	logSlowWrite(ctx, 1001*time.Millisecond, 0, "begin_error", emit)
	logSlowWrite(ctx, 0, 251*time.Millisecond, "rollback", emit)
	if len(lines) != 2 || lines[0] != "slow_write op=test wait_ms=1001 hold_ms=0 outcome=begin_error" || lines[1] != "slow_write op=test wait_ms=0 hold_ms=251 outcome=rollback" {
		t.Fatal(lines)
	}
}

func TestWriteTimingCancellationLogsPhysicalRollbackOnce(t *testing.T) {
	db, err := openScopeDatabase(sqliteDSN(filepath.Join(t.TempDir(), "db.sqlite")), &scopeProcessLease{refs: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	ctx, cancel := context.WithCancel(requesttiming.WithOp(context.Background(), "test.cancel"))
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(260 * time.Millisecond)
	cancel()
	// The pool releases its only connection after the driver's rollback returns.
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != sql.ErrTxDone {
		t.Fatalf("commit after cancellation: %v", err)
	}
	if got := output.String(); strings.Count(got, "slow_write op=test.cancel ") != 1 || !strings.Contains(got, "outcome=rollback") {
		t.Fatal(got)
	}
}
