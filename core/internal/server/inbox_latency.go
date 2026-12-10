package server

import (
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"agent-nexus-core/internal/requesttiming"
)

var inboxSample atomic.Uint64

type inboxStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *inboxStatusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *inboxStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func timeInboxRequest(w http.ResponseWriter, r *http.Request) (http.ResponseWriter, *http.Request, func()) {
	return timeResourceRequest(w, r, "inbox request")
}
func timeResourceRequest(w http.ResponseWriter, r *http.Request, message string) (http.ResponseWriter, *http.Request, func()) {
	start := time.Now()
	id := serverFaultRequestID(w, r)
	ctx, timing := requesttiming.Start(r.Context())
	phases := timing.Durations
	if f := faultFrom(w); f != nil && !f.started.IsZero() {
		phases["auth_admission"] = start.Sub(f.started)
		start = f.started
	}
	writer := &inboxStatusWriter{w, http.StatusOK}
	return writer, r.WithContext(ctx), func() {
		duration := time.Since(start)
		if duration < 500*time.Millisecond && ctx.Err() == nil && writer.status < 400 && inboxSample.Add(1)%100 != 0 {
			return
		}
		elapsed := make(map[string]int64, len(phases))
		for k, d := range phases {
			elapsed[k] = d.Microseconds()
		}
		slog.Info(message, "phase_rows", timing.Rows, "phase_counts", timing.Counts, "method", r.Method, "route", routeTemplate(r), "status", writer.status, "request_id", id, "duration_us", duration.Microseconds(), "phases_us", elapsed, "canceled", ctx.Err() != nil)
	}
}
