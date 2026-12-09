package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"agent-nexus-core/internal/primitives"
)

func resolveAwaitableAsk(w http.ResponseWriter, r *http.Request, opts handlerOptions, ref string) (string, string, bool) {
	store, ok := opts.primitiveStore.(*primitives.Store)
	if !ok {
		if strings.HasPrefix(strings.TrimSpace(ref), "access-request:") {
			writeError(w, 404, "not_found", "ask not found")
			return "", "", false
		}
		return strings.TrimPrefix(strings.TrimSpace(ref), "event:"), "", true
	}
	actorID, kind := "", ""
	if principal, ok := cachedAuthenticatedPrincipal(r); ok && principal != nil {
		actorID = principal.ActorID
		kind = principal.PrincipalKind
	}
	eventID, accessRef, err := store.ResolveAwaitableAsk(r.Context(), actorID, kind, ref)
	if err != nil {
		if errors.Is(err, primitives.ErrNotFound) {
			writeError(w, 404, "not_found", "ask not found")
		} else {
			writeReadInternalError(w, r, err, "cannot read ask")
		}
		return "", "", false
	}
	return eventID, accessRef, true
}

type askOutcomeStore interface {
	AskOutcome(context.Context, string) (map[string]any, error)
}

func handleAskOutcome(w http.ResponseWriter, r *http.Request, opts handlerOptions, streaming bool) {
	prefix := "/asks/"
	if streaming {
		prefix = "/stream/asks/"
	}
	id := strings.TrimPrefix(r.URL.Path, prefix)
	if id == "" || strings.Contains(id, "/") {
		writeError(w, 404, "not_found", "ask not found")
		return
	}
	id, accessRef, ok := resolveAwaitableAsk(w, r, opts, id)
	if !ok {
		return
	}
	store, ok := opts.primitiveStore.(askOutcomeStore)
	if !ok {
		writeError(w, 503, "primitives_unavailable", "ask outcomes unavailable")
		return
	}
	read := func() (map[string]any, error) {
		outcome, err := store.AskOutcome(primitives.WithReadTickSnapshot(r.Context()), id)
		if err != nil {
			return nil, err
		}
		if accessRef != "" {
			outcome["access_request_ref"] = accessRef
		}
		return outcome, nil
	}
	outcome, err := read()
	if err != nil {
		if errors.Is(err, primitives.ErrNotFound) {
			writeError(w, 404, "not_found", "ask not found")
		} else {
			writeReadInternalError(w, r, err, "cannot read ask")
		}
		return
	}
	if !streaming {
		writeJSON(w, 200, outcome)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, 500, "stream_unsupported", "stream unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(kind string, value any) bool {
		b, e := json.Marshal(value)
		if e != nil {
			return false
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, e = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
		flusher.Flush()
		return e == nil
	}
	if !write("outcome", outcome) || outcome["status"] != "open" {
		return
	}
	// Replies already in the first outcome are not repeated as followups.
	lastReply := latestAskFollowupID(outcome)
	tick := time.NewTicker(opts.streamPollInterval)
	defer tick.Stop()
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err = fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-tick.C:
			outcome, err = read()
			if err != nil {
				write("error", map[string]any{"code": "not_found"})
				return
			}
			if !write("outcome", outcome) || outcome["status"] != "open" {
				return
			}
			for _, reply := range newAskFollowups(outcome, lastReply) {
				if !write("followup", reply) {
					return
				}
				lastReply = anyString(reply["event_id"])
			}
		}
	}
}

// latestAskFollowupID is the newest human reply already shown for an ask.
func latestAskFollowupID(outcome map[string]any) string {
	latest, _ := outcome["latest_human_reply"].(map[string]any)
	return anyString(latest["event_id"])
}

// newAskFollowups returns the replies after lastID, oldest first, each with
// the ask and thread refs so a consumer can answer on the thread. When lastID
// has scrolled out of the bounded reply window, every listed reply is new.
func newAskFollowups(outcome map[string]any, lastID string) []map[string]any {
	var replies []map[string]any
	switch list := outcome["human_replies"].(type) {
	case []map[string]any:
		replies = list
	case []any:
		for _, raw := range list {
			if reply, ok := raw.(map[string]any); ok {
				replies = append(replies, reply)
			}
		}
	}
	start := 0
	for i, reply := range replies {
		if lastID != "" && anyString(reply["event_id"]) == lastID {
			start = i + 1
		}
	}
	out := []map[string]any{}
	for _, reply := range replies[start:] {
		event := map[string]any{"ask_id": outcome["ask_id"], "inbox_thread_ref": outcome["inbox_thread_ref"]}
		for k, v := range reply {
			event[k] = v
		}
		out = append(out, event)
	}
	return out
}
