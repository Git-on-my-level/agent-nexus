package commandcenter

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestRosterCacheCoalesces(t *testing.T) {
	path := t.TempDir() + "/test.db"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TABLE changes(v); INSERT INTO changes VALUES(1)"); err != nil {
		t.Fatal(err)
	}
	s := NewStore(db, nil)
	var calls atomic.Int32
	now := time.Now()
	start := make(chan struct{})
	read := func() {
		_, err := s.cachedSignals(context.Background(), now, rosterKey{}, "SELECT 1", nil, func() ([]liveSignal, error) {
			if calls.Add(1) == 1 {
				<-start
			}
			return nil, nil
		})
		if err != nil {
			t.Error(err)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); read() }()
	}
	time.Sleep(10 * time.Millisecond)
	close(start)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("%d fills", calls.Load())
	}
	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err = other.Exec("UPDATE changes SET v=2"); err != nil {
		t.Fatal(err)
	}
	read()
	now = now.Add(-time.Hour)
	read()
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
}
