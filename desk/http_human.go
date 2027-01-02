package desk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func parseEntriesBefore(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, Invalid
	}
	return v, nil
}

func (h api) human(x Human, w WorkspaceID, r *http.Request) (any, error) {
	ctx := r.Context()
	id := ThreadID(r.PathValue("id"))
	ws := []WorkspaceID{w}
	if r.Pattern == "GET /v2/{workspace}/dashboards/{slug}" {
		return dashboardRequest(h.ForHuman(x.ID, ws), r)
	}
	if r.Pattern == "GET /v2/{workspace}/dashboards/{slug}/history" {
		return dashboardHistoryRequest(h.ForHuman(x.ID, ws), r)
	}
	if r.Pattern == "POST /account/inbox" {
		ws = x.Workspaces
	} else if !strings.Contains(r.Pattern, "/inbox/threads") {
		return nil, Forbidden
	}
	s := h.ForHuman(x.ID, ws)
	var roster []Agent
	if w != "" {
		var err error
		roster, err = s.Agents(ctx)
		if err != nil {
			return nil, err
		}
	}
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
		return obj{"threads": list, "next_cursor": page.Next, "counts": page.MailboxCounts(), "agents": recipients(page.Threads, roster), "default_recipient_actor_id": ""}, err
	}
	if r.Method == "POST" {
		var in struct {
			Key         string    `json:"request_key"`
			Body        string    `json:"body"`
			Text        string    `json:"response_text"`
			Note        string    `json:"note"`
			Until       time.Time `json:"until"`
			Version     int64     `json:"version"`
			OptionID    string    `json:"option_id"`
			Comment     string    `json:"comment"`
			Revision    int64     `json:"proposal_revision"`
			ReturnAfter *int64    `json:"return_after_seconds"`
			Item        AskID     `json:"inbox_item_id"`

			Verdicts map[string]string `json:"item_verdicts"`
		}
		// Include the whole journaled payload in the request fingerprint,
		// including client-side metadata outside the transition fields.
		var payload map[string]json.RawMessage
		if r.ContentLength != 0 && (decode(r, &payload) != nil || json.Unmarshal(pack(payload), &in) != nil) {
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
		case "note":
			if in.Body == "" {
				in.Body = in.Note
			}
		case "reply":
			action = "respond"
		default:
			return nil, Forbidden
		}
		if _, err := s.Apply(ctx, id, Event{Kind: action, Body: in.Body, Until: in.Until, Version: in.Version, RequestKey: in.Key, requestBody: payload, OptionID: in.OptionID, Comment: in.Comment, ProposalRevision: in.Revision, ReturnAfterSeconds: in.ReturnAfter, ItemVerdicts: in.Verdicts}); err != nil {
			return nil, err
		}
	}
	var before int64
	if r.Method == "GET" {
		var err error
		before, err = parseEntriesBefore(r.URL.Query().Get("entries_before"))
		if err != nil {
			return nil, err
		}
	}
	t, err := s.GetTail(ctx, w, id, defaultTimelineLimit, before)
	if err != nil {
		return nil, err
	}
	return detail(t, roster), nil
}
func detail(t Thread, roster []Agent) obj {
	id := t.ID
	best, _ := Effective(t.Answers)
	open := t.ClosedAt == nil && t.AskID != "" && best.Assurance != Direct
	entries := []obj{}
	for i, e := range t.Entries {
		seq := e.seq
		if seq == 0 {
			seq = int64(i + 1)
		}
		row := obj{"id": fmt.Sprintf("%s:%d", id, seq-1), "created_at": e.At, "actor": e.Actor}
		switch e.Kind {
		case "create":
			status := "open"
			if best.Assurance == Direct {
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
			row["revision"] = t.ProposalRevision
			row["proposal_revision"] = t.ProposalRevision
			row["supports_replies"] = t.SupportsReplies
			row["options"] = q.Options
			row["if_no_answer"] = q.IfNoAnswer
			row["expires_at"] = q.ExpiresAt
			row["expired"] = t.Expired
			row["evidence"] = q.Evidence
			addVisuals(row, t)
			if len(q.Attachments) > 0 {
				row["attachments"] = attachmentViews(t.Workspace, q.Attachments)
			}
			if len(q.Items) > 0 {
				row["items"] = q.Items
			}
			if len(q.LintWarnings) > 0 {
				row["lint_warnings"] = q.LintWarnings
			}
		case "decide", "relay", "witness":
			row["kind"] = "decision"
			row["proposal_event_id"] = string(id) + ":0"
			row["chosen_text"] = e.Body
			ans := t.decisions[seq]
			row["option_id"], row["comment"], row["proposal_revision"], row["response_text"] = ans.OptionID, ans.Comment, ans.ProposalRevision, ans.Text
			if len(ans.ItemVerdicts) > 0 {
				row["item_verdicts"] = ans.ItemVerdicts
			}
			row["outcome"] = e.Kind
			row["assurance"] = map[string]string{"decide": "direct", "relay": "relayed", "witness": "witnessed"}[e.Kind]
			row["can_correct"] = open && seq > t.answerFloor && (e.Kind == "witness" || best.Assurance == Relayed)
		case "note", "revise":
			row["kind"], row["body"] = e.Kind, e.Body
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
	out := obj{"thread": summary(t), "agents": recipients([]Thread{t}, roster), "participants": []any{}, "summary_text": "", "resolved_at": t.ClosedAt, "resolved_by": nil, "child_threads": []any{}, "entries": entries}
	if t.entriesTruncated {
		out["entries_truncated"] = true
	}
	return out
}

// Desk delivers through its durable outbox. The owner can receive a
// response on check-in, without implying a live bridge or a recent heartbeat.
func recipient(agent Agent) obj {
	return obj{"workspace_id": agent.Workspace, "actor_kind": "agent", "id": agent.ID, "display": agent.ID, "wake_state": "answer_only", "host": "", "active_run": nil, "lifecycle": "active"}
}

func owner(t Thread) obj {
	a := recipient(Agent{t.Agent, t.Workspace})
	if t.Last.Actor.Kind == "agent" && t.Last.Actor.ID == string(t.Agent) {
		a["last_signal_at"] = t.Last.At
	}
	if t.lastUsed != nil {
		a["last_signal_at"] = t.lastUsed
	}
	if t.SupportsReplies {
		switch {
		case t.lastUsed != nil && time.Since(*t.lastUsed) < 90*time.Second:
			a["wake_state"] = "online"
		case t.webhookOnline:
			a["wake_state"] = "online_webhook"
		default:
			a["wake_state"] = "offline"
		}
	}
	return a
}

// Always include the owner, even outside the bounded roster. Agent ids
// are workspace-local even on the account-wide inbox.
func recipients(threads []Thread, roster []Agent) []obj {
	agents := []obj{}
	seen := map[Agent]bool{}
	for _, t := range threads {
		key := Agent{t.Agent, t.Workspace}
		if !seen[key] {
			agents = append(agents, owner(t))
			seen[key] = true
		}
	}
	for _, a := range roster {
		if !seen[a] {
			agents = append(agents, recipient(a))
		}
	}
	return agents
}

func summary(t Thread) obj {
	now := time.Now()
	t.refresh(now)
	open := t.AskID != "" && t.ClosedAt == nil && (t.Turn == "needs_human" || t.OverdueReason != "")
	item := AskID("")
	if open {
		item = t.AskID
	}
	out := obj{
		"supports_replies": t.SupportsReplies, "proposal_revision": t.ProposalRevision,
		"follow_up_pickup_due_at": t.FollowUpPickupDueAt, "follow_up_due_at": t.FollowUpDueAt, "follow_up_picked_up_at": t.FollowUpPickedUpAt,
		"overdue_reason": t.OverdueReason, "close_reason": t.CloseReason, "closed_at": t.ClosedAt, "if_no_answer": t.Ask.IfNoAnswer, "expires_at": t.Ask.ExpiresAt,
		"expired": t.Expired, "evidence": t.Ask.Evidence, "options": t.Ask.Options,
		"thread_id": t.ID, "workspace_id": t.Workspace, "ref": "thread:" + string(t.ID), "subject": t.Ask.Title, "subject_ref": t.Ask.Subject, "mailbox": t.Mailbox(now), "turn": t.Turn, "unread": open, "turn_count": t.Version, "version": t.Version, "owner_agent": owner(t), "last_actor": t.Last.Actor, "last_activity_at": t.Last.At, "last_preview": t.Last.Body, "priority": askPriority, "decide_by": nil, "overdue_for_seconds": 0, "snoozed_until": t.SnoozedUntil, "has_open_proposal": open, "open_inbox_item_id": item, "stakes": nil, "blocks_count": 0, "subject_item": nil, "spawned_from": nil, "delivery": nil}
	if len(t.Ask.LintWarnings) > 0 {
		out["lint_warnings"] = t.Ask.LintWarnings
	}
	return out
}
