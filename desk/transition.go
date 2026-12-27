package desk

import (
	"agent-nexus-desk/internal/validate"
	"agent-nexus-reviewlinks"
	"errors"
	"strings"
)

var (
	Invalid   = errors.New("invalid request")
	Conflict  = errors.New("state conflict")
	Forbidden = errors.New("forbidden")
)

func Transition(t Thread, e Event) (Thread, []Effect, error) {
	a, isAgent := e.Actor.(Agent)
	h, isHuman := e.Actor.(Human)
	if !isAgent && !isHuman || isAgent && a.ID == "" || isHuman && h.ID == "" {
		return t, nil, Forbidden
	}
	creating := e.Kind == "create" || e.Kind == "tell"
	if creating != (t.Version == 0) || t.ClosedAt != nil && e.Kind != "reopen" || e.Version != 0 && e.Version != t.Version {
		return t, nil, Conflict
	}
	actor := PrincipalInfo{string(h.ID), "human", string(h.ID)}
	if isAgent {
		actor = PrincipalInfo{string(a.ID), "agent", string(a.ID)}
		if !creating && (a.Workspace != t.Workspace || e.Kind != "witness" && a.ID != t.Agent) {
			return t, nil, Forbidden
		}
	} else if !h.allows(t.Workspace) {
		return t, nil, Forbidden
	}
	old, answered := Effective(t.Answers)
	// Only free-form asks take a web reply as the answer. When a choice
	// is available, the composer is for clarification until a human picks.
	if e.Kind == "respond" {
		if !isHuman {
			return t, nil, Forbidden
		}
		e.Kind = "reply"
		if t.AskID != "" && old.Assurance != Direct && len(t.Ask.Options) == 0 && strings.TrimSpace(t.Ask.Recommendation) == "" {
			e.Kind = "decide"
		}
	}
	body := strings.TrimSpace(e.Body)
	ans := Answer{Text: body, At: e.At}
	kind := e.Kind
	switch kind {
	case "create", "tell":
		q := e.Ask
		if !isAgent || a.Workspace != e.Receipt.Workspace {
			return t, nil, Forbidden
		}
		if !validate.Brief(q.Title, q.Body, q.Situation, q.Impact, q.Recommendation, q.Why, q.Approval) || !validate.Webhook(q.Webhook) || reviewlinks.ValidateLinks(reviewlinks.Objects(q.Links)) != nil {
			return t, nil, Invalid
		}
		t = Thread{Receipt: e.Receipt, Agent: a.ID, Ask: q}
		body = q.Body
		if kind == "tell" {
			t.AskID = ""
		}
	case "reply":
		if body == "" {
			return t, nil, Invalid
		}
	case "decide":
		if !isHuman {
			return t, nil, Forbidden
		}
		if answered && old.Assurance == Direct {
			return t, nil, Conflict
		}
		ans.Assurance, ans.Human = Direct, h.ID
		if answered && old.Text != body {
			kind = "answer.corrected"
		}
	case "relay":
		if !isAgent {
			return t, nil, Forbidden
		}
		if answered {
			return t, nil, Conflict
		}
		if strings.TrimSpace(e.Evidence) == "" {
			return t, nil, Invalid
		}
		ans.Assurance, ans.Evidence, ans.Relayer = Relayed, e.Evidence, a.ID
	case "witness":
		if !isAgent || a.ID == old.Relayer {
			return t, nil, Forbidden
		}
		if old.Assurance != Relayed || e.Evidence != "" && old.Evidence != e.Evidence {
			return t, nil, Conflict
		}
		ans = old
		ans.Assurance, ans.Witness, ans.At = Witnessed, a.ID, e.At
		body = old.Text
	case "withdraw", "resolve":
		if (kind == "withdraw") != isAgent {
			return t, nil, Forbidden
		}
		if isAgent && (answered || t.AskID == "") {
			return t, nil, Conflict
		}
		t.ClosedAt = &e.At
	case "snooze":
		if !isHuman {
			return t, nil, Forbidden
		}
		if !e.Until.After(e.At) {
			return t, nil, Invalid
		}
		t.SnoozedUntil = &e.Until
	case "reopen":
		if !isHuman || t.ClosedAt == nil {
			return t, nil, Conflict
		}
		t.ClosedAt = nil
	default:
		return t, nil, Invalid
	}
	fx := Effect{Kind: kind}
	if ans.Assurance != 0 {
		if body == "" || t.AskID == "" {
			return t, nil, Invalid
		}
		t.Answers = append(t.Answers[:len(t.Answers):len(t.Answers)], ans)
		fx.Answer = &ans
	}
	// Persist the same open-proposal projection used by mailbox counts and
	// pagination. A relay or witness never takes the human's turn.
	t.Turn = "needs_agent"
	if t.AskID != "" && old.Assurance != Direct && ans.Assurance != Direct {
		t.Turn = "needs_human"
	}
	if kind != "snooze" {
		t.SnoozedUntil = nil
	}
	t.Version++
	t.Last = Entry{e.Kind, body, actor, e.At}
	t.Entries = append(t.Entries[:len(t.Entries):len(t.Entries)], t.Last)
	fx.Entry = t.Last
	return t, []Effect{fx}, nil
}
