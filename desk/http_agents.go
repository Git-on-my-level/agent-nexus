package desk

import (
	"database/sql"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

func parseWait(v string) (time.Duration, error) {
	if v == "" {
		return 0, nil
	}
	if _, err := strconv.Atoi(v); err == nil {
		v += "s"
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 || d > 30*time.Second {
		return 0, Invalid
	}
	return d, nil
}
func agentRequest(s Scope, a Agent, r *http.Request) (any, error) {
	ctx := r.Context()
	id := r.PathValue("id")
	q := r.URL.Query()
	switch r.Pattern {
	case "GET /v2/{workspace}/events":
		var after *int64
		if v := q.Get("after"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return nil, Invalid
			}
			after = &n
		}
		limit := 100
		var err error
		if v := q.Get("limit"); v != "" {
			limit, err = strconv.Atoi(v)
			if err != nil {
				return nil, Invalid
			}
		}
		var kinds []string
		if v := q.Get("kinds"); v != "" {
			kinds = strings.Split(v, ",")
		}
		wait, err := parseWait(q.Get("wait"))
		if err != nil {
			return nil, err
		}
		return s.Events(ctx, a.ID, after, wait, limit, kinds)
	case "GET /v2/{workspace}/asks/{id}":
		before, err := parseEntriesBefore(q.Get("entries_before"))
		if err != nil {
			return nil, err
		}
		t, err := s.GetTail(ctx, a.Workspace, ThreadID(id), defaultTimelineLimit, before)
		if err != nil {
			return nil, err
		}
		if t.Agent != a.ID {
			return nil, Forbidden
		}
		return detail(t, nil), nil
	case "POST /v2/{workspace}/asks/{id}/reply", "POST /v2/{workspace}/asks/{id}/revise":
		return agentSend(s, a, r)
	case "GET /v2/{workspace}/webhook", "PUT /v2/{workspace}/webhook", "DELETE /v2/{workspace}/webhook":
		if r.Method != "GET" {
			var input struct {
				URL string `json:"url"`
			}
			if r.Method == "PUT" && (decode(r, &input) != nil || input.URL == "") {
				return nil, Invalid
			}
			if err := s.SetAgentWebhook(ctx, a, input.URL); err != nil {
				return nil, err
			}
		}
		return s.GetAgentWebhook(ctx, a)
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
			wait, err = parseWait(v)
			if err != nil {
				return nil, Invalid
			}
		}
		threads, err := s.Poll(ctx, a.ID, ids, wait)
		if err != nil {
			return nil, err
		}
		list := []obj{}
		for _, t := range threads {
			ids = slices.DeleteFunc(ids, func(id AskID) bool { return id == t.AskID })
			row := obj{"ask_id": t.AskID, "thread_id": t.ID, "closed_at": t.ClosedAt, "close_reason": t.CloseReason, "version": t.Version, "proposal_revision": t.ProposalRevision, "expired": t.Expired}
			if t.ClosedAt == nil && t.Turn == "needs_agent" && t.followUpVersion > 0 {
				var e *Entry
				if len(t.Entries) == 1 && (t.Entries[0].seq == 0 || t.Entries[0].seq == t.followUpVersion) {
					e = &t.Entries[0]
				} else if t.followUpVersion <= int64(len(t.Entries)) {
					e = &t.Entries[t.followUpVersion-1]
				}
				if e != nil {
					row["pending_follow_up"] = obj{"body": e.Body, "created_at": e.At, "version": t.followUpVersion}
				}
			}
			if ans, ok := Effective(t.Answers); ok {
				row["answer"] = ans
			}
			list = append(list, row)
		}
		out := obj{"asks": list}
		if len(ids) > 0 {
			// Unknown, or another agent's. The caller's other asks still count.
			out["missing_ids"] = ids
		}
		return out, nil
	case "GET /v2/{workspace}/asks/open-count":
		n, err := s.Count(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		failed, err := s.FailedDeliveries(ctx, a.ID, time.Now().UTC())
		return obj{"open_count": n, "failed_deliveries": failed}, err
	case "GET /v2/{workspace}/asks/open":
		return s.OpenAsks(ctx, q.Get("cursor"))
	case "POST /v2/{workspace}/deliveries/claim":
		now := time.Now().UTC()
		o, err := s.Claim(ctx, a.ID, now)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		out := obj{"delivery": nil}
		if err == nil {
			out["delivery"] = o
		}
		out["failed_deliveries"], err = s.FailedDeliveries(ctx, a.ID, now)
		if err != nil {
			// The claim is committed, so hand it over without the count.
			slog.ErrorContext(ctx, "count failed desk deliveries", "workspace_id", a.Workspace, "agent_id", a.ID, "error", err)
			delete(out, "failed_deliveries")
		}
		return out, nil
	case "POST /v2/{workspace}/deliveries/{id}/ack":
		var in struct {
			Attempts int `json:"attempts"`
		}
		if r.ContentLength == 0 || decode(r, &in) != nil || in.Attempts < 1 {
			return nil, Invalid
		}
		return obj{"status": Acknowledged}, s.Ack(ctx, a.ID, id, in.Attempts, time.Now().UTC())
	case "POST /v2/{workspace}/asks/{id}/relay", "POST /v2/{workspace}/asks/{id}/witness", "POST /v2/{workspace}/asks/{id}/withdraw", "POST /v2/{workspace}/tells/{id}/withdraw":
		var in struct {
			Answer     string `json:"answer"`
			Evidence   string `json:"evidence"`
			Reason     string `json:"reason"`
			Version    int64  `json:"version"`
			RequestKey string `json:"request_key"`
		}
		if r.ContentLength != 0 && decode(r, &in) != nil {
			return nil, Invalid
		}
		action := r.Pattern[strings.LastIndex(r.Pattern, "/")+1:]
		if action == "withdraw" {
			in.Answer = in.Reason
		}
		return s.Apply(ctx, ThreadID(id), Event{Actor: a, Kind: action, Body: in.Answer, Evidence: in.Evidence, Version: in.Version, RequestKey: in.RequestKey})
	case "GET /v2/{workspace}/dashboards", "GET /v2/{workspace}/dashboards/{slug}", "PUT /v2/{workspace}/dashboards/{slug}", "DELETE /v2/{workspace}/dashboards/{slug}":
		return dashboardRequest(s, r)
	case "GET /v2/{workspace}/dashboards/{slug}/history":
		return dashboardHistoryRequest(s, r)
	}
	return nil, Forbidden
}
