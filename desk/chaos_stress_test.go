package desk

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIdleEventPool(t *testing.T) {
	for _, path := range []string{":memory:", "file:idle?mode=memory&cache=shared"} {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if s.db.reads != s.db.DB {
			t.Error("memory database split across pools")
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	s := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	a := s.In("w")
	var after int64
	if _, err := a.Events(ctx, "a", &after, 0, 1, nil); err != nil {
		t.Fatal(err)
	}
	if s.db.reads == s.db.DB || s.db.reads.Stats().MaxOpenConnections != 4 || s.db.Stats().MaxOpenConnections != 1 {
		t.Fatal("incorrect pool sizes")
	}
	// Hold all connections. A query on either pool would have to wait.
	for _, db := range []*sql.DB{s.db.DB, s.db.reads, s.db.reads, s.db.reads, s.db.reads} {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if db == s.db.reads {
			for pragma, want := range map[string]int{"query_only": 1, "busy_timeout": 5000} {
				var got int
				if err := conn.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&got); err != nil || got != want {
					t.Fatalf("%s=%d: %v", pragma, got, err)
				}
			}
		}
	}
	for _, cursor := range []int64{0, 100} {
		page, err := a.Events(ctx, "a", &cursor, 0, 1, nil)
		if err != nil || page.NextCursor != cursor || len(page.Events) != 0 {
			t.Fatalf("%+v %v", page, err)
		}
	}
}

// Signal when Events evaluates its wait select, after subscribing.
type pollContext struct {
	context.Context
	ready chan struct{}
	once  sync.Once
}

func (c *pollContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.ready) })
	return c.Context.Done()
}

func TestEventWake(t *testing.T) {
	s := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	a := s.In("w")
	r, err := a.Create(ctx, "a", Ask{Key: "ask", Title: "Ship?"}, false)
	if err != nil {
		t.Fatal(err)
	}
	var cursor int64
	if err = s.db.QueryRow("SELECT max(seq) FROM desk_outbox").Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Events(ctx, "a", &cursor, 0, 1, nil); err != nil {
		t.Fatal(err)
	}
	c := &pollContext{Context: ctx, ready: make(chan struct{})}
	done := make(chan EventPage, 1)
	go func() {
		page, err := a.Events(c, "a", &cursor, 2*time.Second, 1, nil)
		if err != nil {
			t.Error(err)
		}
		done <- page
	}()
	select {
	case <-c.ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err = s.ForHuman("h", []WorkspaceID{"w"}).Apply(ctx, r.ID, Event{Kind: "decide", Body: "yes"}); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-done:
		if len(p.Events) != 1 || p.NextCursor != cursor+1 || p.Events[0].Kind != "decide" {
			t.Fatal(p)
		}
	case <-time.After(750 * time.Millisecond):
		t.Fatal("missed commit notification")
	}
}

func TestExternalEventHead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.db")
	writer, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, err := writer.In("w").Create(ctx, "a", Ask{Key: "key", Title: "Ship?"}, false)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	// Reads must work even if the local writer is checked out.
	held, err := reader.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if _, err = reader.In("w").Get(ctx, "w", r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = reader.ForHuman("h", []WorkspaceID{"w"}).List(ctx, "all", ""); err != nil {
		t.Fatal(err)
	}
	cursor := int64(1)
	poll := func() EventPage {
		page, err := reader.In("w").Events(ctx, "a", &cursor, 0, 10, []string{"snooze"})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	if p := poll(); len(p.Events) != 0 {
		t.Fatal(p)
	}
	if _, err = writer.ForHuman("h", []WorkspaceID{"w"}).Apply(ctx, r.ID, Event{Kind: "snooze", Until: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if p := poll(); len(p.Events) != 1 || p.NextCursor != 2 || p.Events[0].Kind != "snooze" {
		t.Fatal(p)
	}
}

func TestSharedMemoryEventHead(t *testing.T) {
	dsn := "file:desk_shared_head_test?mode=memory&cache=shared"
	writer, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	reader, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, err := writer.In("w").Create(ctx, "a", Ask{Key: "key", Title: "Ship?"}, false)
	if err != nil {
		t.Fatal(err)
	}
	cursor := int64(1)
	if p, err := reader.In("w").Events(ctx, "a", &cursor, 0, 10, []string{"decide"}); err != nil || len(p.Events) != 0 {
		t.Fatalf("seed poll: %+v %v", p, err)
	}
	if _, err = writer.ForHuman("h", []WorkspaceID{"w"}).Apply(ctx, r.ID, Event{Kind: "decide", Body: "yes"}); err != nil {
		t.Fatal(err)
	}
	if p, err := reader.In("w").Events(ctx, "a", &cursor, 0, 10, []string{"decide"}); err != nil || len(p.Events) != 1 || p.NextCursor != 2 || p.Events[0].Kind != "decide" {
		t.Fatalf("post-commit poll: %+v %v", p, err)
	}
}

func TestDeskChaos(t *testing.T) {
	s := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	agent := Agent{"a", "w"}
	if err := s.Register(ctx, agent, "a"); err != nil {
		t.Fatal(err)
	}
	const url = "https://example.org/webhook"
	if err := s.SetAgentWebhook(ctx, agent, url); err != nil {
		t.Fatal(err)
	}
	h := Handler(s, Bearer{s, Human{"h", []WorkspaceID{"w"}}, "h"})
	call := func(token, path, body string) (int, string) {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/v2/w/"+path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	create := func(key string) string {
		r, err := s.In("w").Create(ctx, "a", Ask{Key: key, Title: "Ship?", SupportsReplies: true, Recommendation: "Canary"}, false)
		if err != nil {
			t.Fatal(err)
		}
		return string(r.ID)
	}
	const human = "inbox/threads/"
	end := create("end")
	var wg sync.WaitGroup
	start := make(chan struct{})
	launch := func(fn func()) {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; fn() }()
	}
	post := func(path, body string) {
		if code, data := call("h", human+path, body); code != 200 {
			t.Errorf("%s: %d %s", path, code, data)
		}
	}
	const workers = 3
	for i := 0; i < workers; i++ {
		id := create(fmt.Sprint(i))
		race := create(fmt.Sprint("race", i))
		launch(func() {
			post(id+"/reply", `{"body":"Which build?"}`)
			post(id+"/resolve", "{}")
			post(id+"/reopen", "{}")
			post(id+"/decide", `{"response_text":"ship"}`)
		})
		launch(func() {
			for j := 0; j < 3; j++ {
				post(id+"/note", `{"body":"journal"}`)
				if err := s.UpdateAgentWebhookHealth(ctx, agent, url, "timeout"); err != nil {
					t.Error(err)
				}
			}
		})
		launch(func() {
			revise := make(chan int, 1)
			go func() { code, _ := call("a", "asks/"+race+"/revise", `{"title":"Hold?","version":1}`); revise <- code }()
			d, _ := call("h", human+race+"/decide", `{"response_text":"yes","proposal_revision":1}`)
			v := <-revise
			if !(d == 200 && v == 409 || d == 409 && v == 200) {
				t.Errorf("decide=%d revise=%d", d, v)
			}
			th, err := s.In("w").Get(ctx, "w", ThreadID(race))
			if err != nil || th.Version != 2 || (d == 200) != (th.ClosedAt != nil) || (v == 200) != (th.ProposalRevision == 2) {
				t.Errorf("incorrect winner: %+v %v", th, err)
			}
		})
	}
	const readers = 3
	results := make(chan []int64, readers)
	for i := 0; i < readers; i++ {
		go func() {
			var cursor int64
			var seqs []int64
			defer func() { results <- seqs }()
			for ctx.Err() == nil {
				code, data := call("a", fmt.Sprintf("events?after=%d&wait=1s&limit=2", cursor), "")
				var p EventPage
				if code != 200 || json.Unmarshal([]byte(data), &p) != nil {
					t.Errorf("events: %d %s", code, data)
					return
				}
				for _, e := range p.Events {
					if e.Seq <= cursor {
						t.Errorf("sequence %d after %d", e.Seq, cursor)
						return
					}
					seqs = append(seqs, e.Seq)
					cursor = e.Seq
				}
				if p.NextCursor != cursor {
					t.Errorf("cursor %d want %d", p.NextCursor, cursor)
					return
				}
				if n := len(p.Events); n > 0 && string(p.Events[n-1].ID) == end {
					return
				}
			}
		}()
	}
	close(start)
	finished := make(chan struct{})
	go func() { wg.Wait(); post(end+"/decide", `{"response_text":"done"}`); close(finished) }()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	wh, err := s.GetAgentWebhook(ctx, agent)
	if err != nil || wh.Failures != workers*3 {
		t.Fatalf("webhook %+v %v", wh, err)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT seq FROM desk_outbox WHERE actor_kind='human' ORDER BY seq")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var want []int64
	for rows.Next() {
		var seq int64
		if err := rows.Scan(&seq); err != nil {
			t.Fatal(err)
		}
		want = append(want, seq)
	}
	if rows.Err() != nil || len(want) < workers*4+1 {
		t.Fatalf("outbox %v %v", want, rows.Err())
	}
	for i := 0; i < readers; i++ {
		select {
		case got := <-results:
			if !slices.Equal(got, want) {
				t.Errorf("got %v want %v", got, want)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
