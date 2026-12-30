package desk

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

func agentRequest(s Scope, a Agent, r *http.Request) (any, error) {
	ctx := r.Context()
	id := r.PathValue("id")
	q := r.URL.Query()
	switch r.Pattern {
	case "POST /v2/{workspace}/asks", "POST /v2/{workspace}/tells":
		var ask Ask
		if decode(r, &ask) != nil {
			return nil, Invalid
		}
		if key := r.Header.Get("Idempotency-Key"); key != "" {
			if ask.Key != "" && ask.Key != key {
				return nil, Invalid
			}
			ask.Key = key
		}
		return s.Create(ctx, a.ID, ask, strings.HasSuffix(r.Pattern, "/tells"))
	case "GET /v2/{workspace}/asks":
		if key := q.Get("key"); key != "" {
			return s.Find(ctx, a.ID, key)
		}
		var ids []AskID
		for _, id := range strings.Split(q.Get("ids"), ",") {
			if id == "" {
				return nil, Invalid
			}
			ids = append(ids, AskID(id))
		}
		var wait time.Duration
		if v := q.Get("wait"); v != "" {
			var err error
			wait, err = time.ParseDuration(v)
			if err != nil {
				return nil, Invalid
			}
		}
		threads, err := s.Poll(ctx, a.ID, ids, wait)
		list := []obj{}
		for _, t := range threads {
			row := obj{"ask_id": t.AskID, "thread_id": t.ID, "closed_at": t.ClosedAt}
			if ans, ok := Effective(t.Answers); ok {
				row["answer"] = ans
			}
			list = append(list, row)
		}
		return obj{"asks": list}, err
	case "GET /v2/{workspace}/asks/open-count":
		n, err := s.Count(ctx, a.ID)
		return obj{"open_count": n}, err
	case "POST /v2/{workspace}/deliveries/claim":
		o, err := s.Claim(ctx, a.ID, time.Now().UTC())
		if err == sql.ErrNoRows {
			return obj{"delivery": nil}, nil
		}
		return obj{"delivery": o}, err
	case "POST /v2/{workspace}/deliveries/{id}/ack":
		return obj{"status": Acknowledged}, s.Ack(ctx, a.ID, id, time.Now().UTC())
	case "POST /v2/{workspace}/asks/{id}/relay", "POST /v2/{workspace}/asks/{id}/witness", "POST /v2/{workspace}/asks/{id}/withdraw", "POST /v2/{workspace}/tells/{id}/withdraw":
		var in struct {
			Answer   string `json:"answer"`
			Evidence string `json:"evidence"`
			Reason   string `json:"reason"`
			Version  int64  `json:"version"`
		}
		if r.ContentLength != 0 && decode(r, &in) != nil {
			return nil, Invalid
		}
		action := r.Pattern[strings.LastIndex(r.Pattern, "/")+1:]
		if action == "withdraw" {
			in.Answer = in.Reason
		}
		return s.Apply(ctx, ThreadID(id), Event{Actor: a, Kind: action, Body: in.Answer, Evidence: in.Evidence, Version: in.Version})
	case "GET /v2/{workspace}/dashboards", "GET /v2/{workspace}/dashboards/{slug}", "PUT /v2/{workspace}/dashboards/{slug}":
		return dashboardRequest(s, r)
	}
	return nil, Forbidden
}
