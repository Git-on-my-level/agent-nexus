package server

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"agent-nexus-core/internal/requesttiming"

	"github.com/google/uuid"
)

// Names are fixed internal phases; never include resource or principal data.
func addServerTiming(w http.ResponseWriter, name string, started time.Time) {
	w.Header().Add("Server-Timing", fmt.Sprintf("%s;dur=%.3f", name, float64(time.Since(started))/float64(time.Millisecond)))
}

// Used for selected finite JSON routes. The inclusive core duration lets
// callers distinguish Core handling from proxy and network time.
type serverTimingWriter struct {
	http.ResponseWriter
	started  time.Time
	headerAt time.Time
	status   int
}

func (w *serverTimingWriter) WriteHeader(status int) {
	if w.headerAt.IsZero() {
		w.headerAt = time.Now()
		w.status = status
		addServerTiming(w.ResponseWriter, "core", w.started)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *serverTimingWriter) Write(body []byte) (int, error) {
	if w.headerAt.IsZero() {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *serverTimingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *serverTimingWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

var messageAppendSample atomic.Uint64

func timeMessageAppend(w http.ResponseWriter, r *http.Request, threadID string, handlerStart time.Time) (*http.Request, func()) {
	writer, ok := w.(*serverTimingWriter)
	if !ok {
		return r, func() {}
	}
	id := serverFaultRequestID(w, r)
	ctx, timing := requesttiming.Start(r.Context())
	return r.WithContext(ctx), func() {
		duration := time.Since(writer.started)
		canceled := ctx.Err() != nil
		if duration < 500*time.Millisecond && !canceled && writer.status < 400 && messageAppendSample.Add(1)%100 != 0 {
			return
		}
		elapsed := make(map[string]int64, len(timing.Durations)+2)
		for name, d := range timing.Durations {
			elapsed[name] = d.Microseconds()
		}
		elapsed["before_handler"] = handlerStart.Sub(writer.started).Microseconds()
		if preparedAt := timing.Marks["event_prepared"]; !preparedAt.IsZero() {
			elapsed["event_prepare"] = preparedAt.Sub(handlerStart).Microseconds()
		}
		committedAt := timing.Marks["event_committed"]
		if !committedAt.IsZero() && !writer.headerAt.IsZero() {
			elapsed["commit_to_headers"] = writer.headerAt.Sub(committedAt).Microseconds()
		}
		// Card clients send a UUID. A deterministic fingerprint lets operators
		// compare their existing traffic without logging resource identifiers.
		var threadKey string
		if thread, err := uuid.Parse(strings.TrimSpace(threadID)); err == nil {
			sum := sha256.Sum256(thread[:])
			threadKey = fmt.Sprintf("%x", sum[:16])
		}
		slog.Info("message append request", "request_id", id, "thread_key", threadKey,
			"status", writer.status, "duration_us", duration.Microseconds(), "phases_us", elapsed,
			"committed", !committedAt.IsZero(), "canceled", canceled)
	}
}
