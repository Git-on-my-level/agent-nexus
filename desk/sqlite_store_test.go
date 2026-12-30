package desk

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestConcurrentHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.db")
	writer, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	drain, err := Open("file:" + path + "?mode=rw&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer drain.Close()
	for pragma, want := range map[string]string{
		"foreign_keys": "1", "busy_timeout": "5000", "journal_mode": "wal",
		"cache_size": "-32000", "temp_store": "2", "wal_autocheckpoint": "1000", "synchronous": "2",
	} {
		var got string
		if err := drain.db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %q, want %q: %v", pragma, got, want, err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const count = 100
	agent := writer.In("w")
	human := writer.ForHuman("h", []WorkspaceID{"w"})
	worker := drain.In("w")
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 2*count; {
			ev, err := worker.Claim(ctx, "a", time.Now())
			if err == sql.ErrNoRows {
				time.Sleep(time.Millisecond)
				continue
			}
			if err != nil {
				t.Errorf("claim %d: %v", i, err)
				return
			}
			if err := worker.Ack(ctx, "a", ev.DeliveryID, time.Now()); err != nil {
				t.Errorf("ack %d: %v", i, err)
				return
			}
			i++
		}
	}()
	defer wg.Wait()
	defer func() {
		if t.Failed() {
			cancel()
		}
	}()
	for i := range count {
		r, err := agent.Create(ctx, "a", Ask{Key: fmt.Sprint(i), Title: "What time?"}, false)
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		if _, err := human.Apply(ctx, r.ID, Event{Kind: "decide", Body: "Noon", RequestKey: "k"}); err != nil {
			t.Fatalf("decide %d: %v", i, err)
		}
	}
	wg.Wait()
	// Both handles submit the same requests concurrently.
	for _, store := range []*SQLiteStore{writer, drain} {
		for i := range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				q := Ask{Key: fmt.Sprintf("burst-%d", i), Title: "Ready?"}
				r, err := store.In("w").Create(ctx, "a", q, false)
				if err != nil {
					t.Error(err)
					return
				}
				if i%2 == 0 {
					h := store.ForHuman("h", []WorkspaceID{"w"})
					if _, err := h.Apply(ctx, r.ID, Event{Kind: "decide", Body: "Yes", RequestKey: "k"}); err != nil {
						t.Error(err)
					}
				}
			}()
		}
	}
	wg.Wait()
	checkCounts(t, drain)
}

func TestHumanRequestScope(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	r, err := s.In("w").Create(ctx, "a", Ask{Key: "one", Title: "News"}, true)
	if err != nil {
		t.Fatal(err)
	}
	e := Event{Kind: "reply", RequestKey: "key"}
	h := s.ForHuman("h", []WorkspaceID{"w"})
	if _, err := h.Apply(ctx, r.ID, e); err != Invalid {
		t.Fatal(err)
	}
	e.Body = "OK"
	for i, who := range []HumanID{"h", "other"} {
		scope := s.ForHuman(who, []WorkspaceID{"w"})
		for range 2 {
			got, err := scope.Apply(ctx, r.ID, e)
			if err != nil || got.Version != int64(i+2) || len(got.Answers) != 0 {
				t.Fatal(got, err)
			}
		}
	}
}

func TestReopenRebuildsRelayMailbox(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	agent := s.In("w")
	for _, key := range []string{"relay", "direct", "tell"} {
		r, err := agent.Create(ctx, "a", Ask{Key: key, Title: key}, key == "tell")
		if err != nil {
			t.Fatal(err)
		}
		switch key {
		case "relay":
			_, err = agent.Apply(ctx, r.ID, Event{Actor: Agent{"a", "w"}, Kind: "relay", Body: "yes", Evidence: "chat"})
		case "direct":
			_, err = s.ForHuman("h", []WorkspaceID{"w"}).Apply(ctx, r.ID, Event{Kind: "decide", Body: "yes"})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// Simulate a pre-migration database.
	if _, err := s.db.Exec("DELETE FROM desk_migrations WHERE name='direct-answer-turn'; UPDATE desk_threads SET turn='needs_agent'"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	page, err := reopened.ForHuman("h", []WorkspaceID{"w"}).List(ctx, "inbox", "")
	if err != nil || len(page.Threads) != 1 || page.Threads[0].Ask.Key != "relay" || page.Counts["done"] != 1 || page.Counts["fyi"] != 1 || page.Counts["waiting"] != 0 {
		t.Fatal(page, err)
	}
}
