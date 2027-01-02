package desk

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// openStream returns a reader of SSE frames. It fails the test, rather than
// hanging, if a frame does not arrive.
func openStream(t *testing.T, server *httptest.Server, path string) (*http.Response, func() string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer h")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	lines := bufio.NewReader(resp.Body)
	return resp, func() string {
		t.Helper()
		var frame strings.Builder
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				t.Fatalf("stream ended after %q: %v", frame.String(), err)
			}
			if line == "\n" {
				return frame.String()
			}
			frame.WriteString(line)
		}
	}
}

func inboxFrame(w string) string {
	return "event: inbox\ndata: {\"workspace_id\":\"" + w + "\"}\n"
}

func expectFrame(t *testing.T, next func() string, want string) {
	t.Helper()
	if got := next(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestInboxStream(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	if err := s.Register(ctx, Agent{"a", "w"}, "a"); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	h := Handler(s, Bearer{s, Human{"h", []WorkspaceID{"w", "other"}}, "h"})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
		if r.Method == "GET" && r.Header.Get("Authorization") == "Bearer h" && strings.HasPrefix(r.URL.Path, "/v2/w/") {
			close(ended)
		}
	}))
	// The stream must outlive both server timeouts.
	server.Config.ReadTimeout = 200 * time.Millisecond
	server.Config.WriteTimeout = 200 * time.Millisecond
	server.Start()
	defer server.Close()

	for _, c := range []struct {
		method, token, path string
		code                int
	}{
		{"GET", "", "/v2/w/inbox/stream", 401},
		{"GET", "wrong", "/v2/w/inbox/stream", 401},
		{"GET", "a", "/v2/w/inbox/stream", 403},
		{"GET", "h", "/v2/outside/inbox/stream", 403},
		{"POST", "h", "/v2/w/inbox/stream", 405},
		{"HEAD", "h", "/v2/w/inbox/stream", 200},
	} {
		req, _ := http.NewRequest(c.method, server.URL+c.path, nil)
		req.Header.Set("Authorization", "Bearer "+c.token)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.code {
			t.Errorf("%s %s as %q: got %d, want %d", c.method, c.path, c.token, resp.StatusCode, c.code)
		}
	}

	resp, next := openStream(t, server, "/v2/w/inbox/stream")
	for name, want := range map[string]string{"Content-Type": "text/event-stream", "Cache-Control": "no-cache, no-store", "X-Accel-Buffering": "no"} {
		if got := resp.Header.Get(name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	expectFrame(t, next, ": connected\n")
	time.Sleep(500 * time.Millisecond)

	// Another workspace's commit is silent. If it weren't, its event would
	// arrive first.
	if _, err := s.In("other").Create(ctx, "a", Ask{Title: "Elsewhere", Key: "k"}, false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * inboxStreamDebounce)
	r, err := s.In("w").Create(ctx, "a", Ask{Title: "Secret title", Key: "k"}, false)
	if err != nil {
		t.Fatal(err)
	}
	expectFrame(t, next, inboxFrame("w"))
	// A human's own change wakes their other windows.
	if _, err := s.ForHuman("h", []WorkspaceID{"w"}).Apply(ctx, r.ID, Event{Kind: "resolve"}); err != nil {
		t.Fatal(err)
	}
	expectFrame(t, next, inboxFrame("w"))

	resp.Body.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler outlived its client")
	}
}

func TestServeInboxStream(t *testing.T) {
	changes := make(chan WorkspaceID)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ServeInboxStream(w, r, changes, []WorkspaceID{"w", "x"}, 400*time.Millisecond)
	}))
	defer server.Close()
	resp, next := openStream(t, server, "/")
	expectFrame(t, next, ": connected\n")
	expectFrame(t, next, ": keepalive\n")
	for _, w := range []WorkspaceID{"x", "w", "unauthorized", "x", "w"} {
		changes <- w
	}
	// A burst becomes one event per authorized workspace.
	expectFrame(t, next, inboxFrame("w"))
	expectFrame(t, next, inboxFrame("x"))
	expectFrame(t, next, ": keepalive\n")
	close(changes)
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
}

func TestSubscribe(t *testing.T) {
	s := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	create := func(w WorkspaceID, key string) {
		t.Helper()
		if _, err := s.In(w).Create(ctx, "a", Ask{Title: "Ship?", Key: key}, false); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(c <-chan WorkspaceID) (WorkspaceID, bool) {
		t.Helper()
		select {
		case w, ok := <-c:
			return w, ok
		case <-time.After(5 * time.Second):
			t.Fatal("no change")
			return "", false
		}
	}
	create("w", "before")
	changed := s.Changed()
	sub := s.Subscribe(ctx, []WorkspaceID{"w", "x"})
	select {
	case <-changed:
		t.Fatal("changed without a commit")
	default:
	}
	// Commits are kept until the subscriber is ready to receive.
	create("x", "1")
	<-changed
	create("other", "1")
	if w, _ := receive(sub); w != "x" {
		t.Fatal(w)
	}
	// A replayed request changes nothing.
	create("x", "1")
	create("w", "1")
	if w, _ := receive(sub); w != "w" {
		t.Fatal(w)
	}
	cancel()
	if w, ok := receive(sub); ok {
		t.Fatal(w)
	}
}
