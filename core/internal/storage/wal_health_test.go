package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"agent-nexus-core/internal/requesttiming"
)

func TestWALHealthTickAndSnapshot(t *testing.T) {
	ctx := context.Background()
	w, err := InitializeServingWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	p := w.processLock.health
	now := time.Now().UTC()
	p.now = func() time.Time { return now }
	tx, err := w.DB().BeginTx(requesttiming.WithOp(ctx, "GET /agents"), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var one int
	if err := tx.QueryRow("SELECT 1").Scan(&one); err != nil {
		t.Fatal(err)
	}
	now = now.Add(4 * time.Second)
	fake := &fakeWALExecutor{passive: walCheckpointResult{logFrames: 11, checkpointedFrames: 3}}
	watch := &walWatchdog{health: p, config: sqliteMaintenanceConfig{warnBytes: 100, pinnedRuns: 3}, statWAL: func() (int64, error) { return 200, nil }, openExecutor: func(context.Context) (walCheckpointExecutor, error) { return fake, nil }, logf: func(string, ...any) {}}
	path := filepath.Join(w.Layout().LogsDir, "wal-health.json")
	read := func() *WALHealth {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var h WALHealth
		if err := json.Unmarshal(data, &h); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(&h, w.WALHealth(ctx)) {
			t.Fatalf("file and health differ: %+v %+v", h, w.WALHealth(ctx))
		}
		return &h
	}
	if h := read(); h.Pinned || h.LogFrames != -1 || h.BootID == "" {
		t.Fatal(h)
	}
	for i := 1; i <= 3; i++ {
		watch.tick(ctx)
		h := read()
		if !h.Pinned || h.PinnedConsecutive != i || h.PinnedSince == nil || h.OldestReadSnapshotOp != "GET /agents" || h.OldestReadSnapshotSeconds != int64(i+3) {
			t.Fatal(h)
		}
		now = now.Add(time.Second)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	fake.passive.checkpointedFrames = 11
	watch.tick(ctx)
	if h := read(); h.Pinned || h.PinnedSince != nil || h.OldestReadSnapshotOp != "" || h.CheckpointedFrames != 11 {
		t.Fatal(h)
	}
	fake.passiveErr = errors.New("checkpoint failed")
	watch.tick(ctx)
	if h := read(); h.Pinned || h.Busy != -1 || h.LogFrames != -1 {
		t.Fatal(h)
	}
}

func TestWALHealthFileAtomic(t *testing.T) {
	p := newWALPublisher(t.TempDir(), time.Minute)
	p.publish(0, unknownCheckpoint(), 0)
	var readers sync.WaitGroup
	done := make(chan struct{})
	readers.Add(1)
	go func() {
		defer readers.Done()
		for {
			select {
			case <-done:
				return
			default:
			}
			b, err := os.ReadFile(filepath.Join(p.dir, "wal-health.json"))
			var h WALHealth
			if err != nil || json.Unmarshal(b, &h) != nil || h.BootID != p.bootID {
				t.Errorf("incomplete observation: %q, %v", b, err)
				return
			}
		}
	}()
	for i := 0; i < 100; i++ {
		p.publish(int64(i), unknownCheckpoint(), 0)
	}
	close(done)
	readers.Wait()
}
