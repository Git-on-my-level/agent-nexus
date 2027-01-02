package desk

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type obj = map[string]any
type api struct {
	Store
	Authenticator
}

func Handler(s Store, a Authenticator) http.Handler {
	h := api{s, a}
	m := http.NewServeMux()
	for _, route := range []string{"GET /events", "GET /asks/{id}", "POST /asks/{id}/reply", "POST /asks/{id}/revise", "GET /webhook", "PUT /webhook", "DELETE /webhook", "POST /asks", "GET /asks", "GET /asks/open-count", "GET /asks/open", "POST /asks/{id}/withdraw", "POST /asks/{id}/relay", "POST /asks/{id}/witness", "POST /tells", "POST /tells/{id}/withdraw", "POST /deliveries/claim", "POST /deliveries/{id}/ack", "PUT /dashboards/{slug}", "DELETE /dashboards/{slug}", "GET /dashboards/{slug}", "GET /dashboards/{slug}/history", "GET /dashboards"} {
		method, path, _ := strings.Cut(route, " ")
		m.HandleFunc(method+" /v2/{workspace}"+path, h.handle)
	}
	h.routeAttachments(m)
	m.HandleFunc("POST /account/inbox", h.handle)
	m.HandleFunc("GET /v2/{workspace}/inbox/stream", h.inboxStream)
	m.HandleFunc("GET /v2/{workspace}/inbox/threads", h.handle)
	m.HandleFunc("GET /v2/{workspace}/inbox/threads/{id}", h.handle)
	m.HandleFunc("POST /v2/{workspace}/inbox/threads/{id}/{action}", h.handle)
	return m
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return Invalid
	}
	return nil
}

type ValidationError struct {
	Details []string
}

func (e *ValidationError) Error() string { return Invalid.Error() }
func (e *ValidationError) Unwrap() error { return Invalid }

func (h api) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	p, err := h.Principal(r)
	var out any
	code := 200
	ws := WorkspaceID(r.PathValue("workspace"))
	if err != nil {
		code = 401
		out = obj{"error": "unauthorized"}
	} else {
		err = Forbidden
		switch x := p.(type) {
		case Agent:
			if ws != "" && ws == x.Workspace && x.ID != "" {
				out, err = agentRequest(h.In(ws), x, r)
			}
		case Human:
			if x.ID != "" && (r.Pattern == "POST /account/inbox" || x.allows(ws)) {
				out, err = h.human(x, ws, r)
			}
		}
		if err != nil {
			switch {
			case errors.Is(err, sql.ErrNoRows):
				code = 404
			case errors.Is(err, Forbidden):
				code = 403
			case errors.Is(err, Invalid):
				code = 400
			case errors.Is(err, Conflict):
				code = 409
			default:
				code = 500
			}
			body := obj{"error": http.StatusText(code)}
			var lint *LintError
			var stale *staleVersion
			if errors.As(err, &lint) {
				code = 422
				body = obj{"error": lint.Error(), "findings": lint.Findings}
			}
			if errors.As(err, &stale) {
				body = obj{"error": "conflict", "current_version": stale.current, "entries_since": stale.entries}
				if stale.truncated {
					body["entries_since_truncated"] = true
				}
			}
			var ve *ValidationError
			if errors.As(err, &ve) && len(ve.Details) > 0 {
				body["details"] = ve.Details
			}
			out = body
		}
	}
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(out)
}
