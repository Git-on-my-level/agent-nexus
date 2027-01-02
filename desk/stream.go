package desk

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"
)

const (
	// InboxStreamKeepalive is the keepalive ServeInboxStream uses by default.
	InboxStreamKeepalive = 25 * time.Second
	inboxStreamDebounce  = 100 * time.Millisecond
	inboxStreamWriteWait = 10 * time.Second
)

// Subscriber is implemented by stores that can report thread changes.
type Subscriber interface {
	// Subscribe names each workspace in the list after its threads change.
	// Changes made before the subscriber receives are merged. The channel
	// closes when ctx ends.
	Subscribe(context.Context, []WorkspaceID) <-chan WorkspaceID
}

var _ Subscriber = (*SQLiteStore)(nil)

// Changed returns a channel that closes at the next thread commit in any
// workspace. Call it before reading state, so no commit slips past the wait.
// Commits by other processes do not close it.
func (s *SQLiteStore) Changed() <-chan struct{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.changed
}

// revision reads the commit counters of ws and the channel for the next commit
// together.
func (s *SQLiteStore) revision(ws []WorkspaceID) ([]uint64, <-chan struct{}) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]uint64, len(ws))
	for i, w := range ws {
		out[i] = s.revisions[w]
	}
	return out, s.changed
}

// Subscribe implements Subscriber for commits made through this store. Every
// commit after it returns is reported.
func (s *SQLiteStore) Subscribe(ctx context.Context, workspaces []WorkspaceID) <-chan WorkspaceID {
	ws := slices.Clone(workspaces)
	out := make(chan WorkspaceID)
	seen, changed := s.revision(ws)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
			}
			var now []uint64
			now, changed = s.revision(ws)
			for i, w := range ws {
				if now[i] == seen[i] {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case out <- w:
				}
			}
			seen = now
		}
	}()
	return out
}

// inboxStream checks access when the stream opens. Events carry no thread
// content, and the reads they prompt are authorized on their own.
func (h api) inboxStream(w http.ResponseWriter, r *http.Request) {
	p, err := h.Principal(r)
	if err != nil {
		attachmentJSON(w, 401, obj{"error": "unauthorized"})
		return
	}
	ws := WorkspaceID(r.PathValue("workspace"))
	human, ok := p.(Human)
	if !ok || human.ID == "" || !human.allows(ws) {
		attachmentJSON(w, 403, obj{"error": http.StatusText(403)})
		return
	}
	store, ok := h.Store.(Subscriber)
	if !ok {
		attachmentJSON(w, 501, obj{"error": http.StatusText(501)})
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	workspaces := []WorkspaceID{ws}
	ServeInboxStream(w, r, store.Subscribe(ctx, workspaces), workspaces, InboxStreamKeepalive)
}

// ServeInboxStream sends an "inbox" server-sent event for each workspace
// received from changes, until the request ends or changes closes. Bursts are
// merged into one event per workspace. The caller must authorize workspaces
// first; changes to any other workspace are dropped. Subscribe before calling,
// with a context that ends when this returns. A keepalive of zero or less uses
// InboxStreamKeepalive.
//
// Events only say that a workspace changed. Clients should refresh on each one
// and after every (re)connect, since missed events are not replayed.
func ServeInboxStream(w http.ResponseWriter, r *http.Request, changes <-chan WorkspaceID, workspaces []WorkspaceID, keepalive time.Duration) {
	if keepalive <= 0 {
		keepalive = InboxStreamKeepalive
	}
	rc := http.NewResponseController(w)
	// A server read timeout would otherwise cancel the request context. Ignore
	// writers without deadlines, which have no timeout to lift.
	_ = rc.SetReadDeadline(time.Time{})
	send := func(b []byte) bool {
		// Bound each write, not the stream. Clear the deadline afterwards: an
		// idle HTTP/2 stream is reset when one passes.
		_ = rc.SetWriteDeadline(time.Now().Add(inboxStreamWriteWait))
		defer rc.SetWriteDeadline(time.Time{})
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache, no-store")
	header.Set("X-Accel-Buffering", "no")
	// A GET route also matches HEAD, which has no body to stream.
	if r.Method == http.MethodHead || !send([]byte(": connected\n\n")) {
		return
	}
	idle := time.NewTicker(keepalive)
	defer idle.Stop()
	pending := map[WorkspaceID]bool{}
	var due <-chan time.Time
	for {
		select {
		case <-r.Context().Done():
			return
		case id, ok := <-changes:
			if !ok {
				return
			}
			if !slices.Contains(workspaces, id) {
				continue
			}
			pending[id] = true
			// Later changes don't extend the wait, so steady traffic still sends.
			if due == nil {
				due = time.After(inboxStreamDebounce)
			}
		case <-due:
			var b bytes.Buffer
			for _, id := range slices.Sorted(maps.Keys(pending)) {
				fmt.Fprintf(&b, "event: inbox\ndata: %s\n\n", pack(obj{"workspace_id": id}))
			}
			if !send(b.Bytes()) {
				return
			}
			clear(pending)
			due = nil
			idle.Reset(keepalive)
		case <-idle.C:
			if !send([]byte(": keepalive\n\n")) {
				return
			}
		}
	}
}
