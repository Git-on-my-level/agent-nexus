package desk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (h api) human(x Human, w WorkspaceID, r *http.Request) (any, error) {
	ctx := r.Context()
	id := ThreadID(r.PathValue("id"))
	ws := []WorkspaceID{w}
	if r.Pattern == "POST /account/inbox" {
		ws = x.Workspaces
	} else if !strings.Contains(r.Pattern, "/inbox/threads") {
		return nil, Forbidden
	}
	s := h.ForHuman(x.ID, ws)
	if id == "" {
		var q struct {
			Mailbox Mailbox `json:"mailbox"`
			Cursor  string  `json:"cursor"`
		}
		q.Mailbox = Mailbox(r.URL.Query().Get("mailbox"))
		q.Cursor = r.URL.Query().Get("cursor")
		if w == "" && r.ContentLength != 0 && json.NewDecoder(r.Body).Decode(&q) != nil {
			return nil, Invalid
		}
		if q.Mailbox == "" {
			q.Mailbox = "inbox"
		}
		page, err := s.List(ctx, q.Mailbox, q.Cursor)
		list := []obj{}
		for _, t := range page.Threads {
			list = append(list, summary(t))
		}
		return obj{"threads": list, "next_cursor": page.Next, "counts": page.Counts, "agents": []any{}, "default_recipient_actor_id": ""}, err
	}
	if r.Method == "POST" {
		var in struct {
			Body    string    `json:"body"`
			Text    string    `json:"response_text"`
			Note    string    `json:"note"`
			Until   time.Time `json:"until"`
			Version int64     `json:"version"`
			Item    AskID     `json:"inbox_item_id"`
		}
		if r.ContentLength != 0 && json.NewDecoder(r.Body).Decode(&in) != nil {
			return nil, Invalid
		}
		action := r.PathValue("action")
		switch action {
		case "decide":
			if in.Item != "" && in.Item != AskID(id) {
				return nil, Conflict
			}
			in.Body = in.Text
		case "resolve", "snooze", "reopen":
			in.Body = in.Note
		case "reply":
		default:
			return nil, Forbidden
		}
		if _, err := s.Apply(ctx, id, Event{Kind: action, Body: in.Body, Until: in.Until, Version: in.Version}); err != nil {
			return nil, err
		}
	}
	t, err := s.Get(ctx, w, id)
	if err != nil {
		return nil, err
	}
	entries := []obj{}
	for i, e := range t.Entries {
		row := obj{"id": fmt.Sprintf("%s:%d", id, i), "created_at": e.At, "actor": e.Actor}
		switch e.Kind {
		case "create":
			status := "open"
			if len(t.Answers) > 0 {
				status = "answered"
			} else if t.ClosedAt != nil {
				status = "withdrawn"
			}
			q := t.Ask
			row["kind"] = "proposal"
			row["inbox_item_id"] = t.AskID
			row["status"] = status
			row["title"] = q.Title
			row["situation"] = q.Situation
			row["impact"] = q.Impact
			row["details"] = q.Body
			row["recommendation"] = q.Recommendation
			row["recommendation_why"] = q.Why
			row["alternatives"] = q.Options
			row["review_links"] = q.Links
			row["revision"] = 0
		case "decide", "relay", "witness":
			row["kind"] = "decision"
			row["proposal_event_id"] = string(id) + ":0"
			row["chosen_text"] = e.Body
			row["outcome"] = e.Kind
		case "reply", "tell":
			row["kind"] = "message"
			row["body"] = e.Body
			row["links"] = []any{}
			row["evidence"] = []any{}
		default:
			row["kind"] = "system"
			row["subtype"] = e.Kind
			row["text"] = e.Body
		}
		entries = append(entries, row)
	}
	return obj{"thread": summary(t), "participants": []any{}, "summary_text": "", "resolved_at": t.ClosedAt, "resolved_by": nil, "child_threads": []any{}, "entries": entries}, nil
}
func summary(t Thread) obj {
	open := t.AskID != "" && t.ClosedAt == nil && t.Turn == "needs_human"
	item := AskID("")
	if open {
		item = t.AskID
	}
	return obj{"thread_id": t.ID, "workspace_id": t.Workspace, "ref": "thread:" + string(t.ID), "subject": t.Ask.Title, "subject_ref": t.Ask.Subject, "mailbox": t.Mailbox(time.Now()), "turn": t.Turn, "unread": open, "turn_count": t.Version, "version": t.Version, "owner_agent": obj{"actor_kind": "agent", "id": t.Agent, "display": t.Agent, "wake_state": "offline", "host": "", "active_run": nil, "lifecycle": "active"}, "last_actor": t.Last.Actor, "last_activity_at": t.Last.At, "last_preview": t.Last.Body, "priority": "normal", "decide_by": nil, "overdue_for_seconds": 0, "snoozed_until": t.SnoozedUntil, "has_open_proposal": open, "open_inbox_item_id": item, "stakes": nil, "blocks_count": 0, "subject_item": nil, "spawned_from": nil, "delivery": nil}
}
