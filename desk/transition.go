package desk

import (
	"errors"
	"maps"
	"strings"
	"time"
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
	if e.Kind == "decide" && e.ProposalRevision > 0 {
		if e.ProposalRevision != t.ProposalRevision {
			return t, nil, Conflict
		}
		e.Version = 0
	}
	if creating != (t.Version == 0) || t.ClosedAt != nil && e.Kind != "reopen" && e.Kind != "delivery_failed" && e.Kind != "note" || e.Version != 0 && e.Version != t.Version {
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
	if e.Kind == "respond" || isHuman && e.Kind == "reply" {
		if !isHuman {
			return t, nil, Forbidden
		}
		e.Kind = "reply"
		if t.AskID != "" && old.Assurance != Direct && len(t.Ask.Options) == 0 && len(t.Ask.Items) == 0 && strings.TrimSpace(t.Ask.Recommendation) == "" {
			e.Kind = "decide"
		}
	}
	body := strings.TrimSpace(e.Body)
	ans := Answer{Text: body, At: e.At, ProposalRevision: t.ProposalRevision}
	kind := e.Kind
	switch kind {
	case "create", "tell":
		q := e.Ask
		if !isAgent || a.Workspace != e.Receipt.Workspace {
			return t, nil, Forbidden
		}
		q.normalize()
		if kind == "tell" && strings.TrimSpace(q.Title) == "" {
			return t, nil, Invalid
		}
		if err := q.check(); err != nil {
			return t, nil, err
		}
		if kind == "create" && !e.validated {
			if f := q.findings(); len(f) > 0 {
				return t, nil, &LintError{f}
			}
		}
		t = Thread{Receipt: e.Receipt, Agent: a.ID, Ask: q, ProposalRevision: 1, SupportsReplies: q.SupportsReplies, Turn: "needs_human"}
		body = q.Body
		if kind == "tell" {
			t.AskID = ""
			t.Turn = "needs_agent"
		}
	case "note":
		if !isHuman {
			return t, nil, Forbidden
		}
		if body == "" {
			return t, nil, Invalid
		}
	case "revise":
		if !isAgent || t.AskID == "" {
			return t, nil, Forbidden
		}
		q := e.Ask
		q.normalize()
		if err := q.check(); err != nil {
			return t, nil, err
		}
		if !e.validated {
			if f := q.findings(); len(f) > 0 {
				return t, nil, &LintError{f}
			}
		}
		t.ProposalRevision++
		t.Ask = q
		t.SupportsReplies = q.SupportsReplies
		t.resetAnswer()
		t.returnToHuman()
	case "reply":
		if body == "" {
			return t, nil, Invalid
		}
		if isAgent {
			if e.SupportsReplies != nil {
				t.Ask.SupportsReplies = *e.SupportsReplies
				t.SupportsReplies = *e.SupportsReplies
			}
			t.returnToHuman()
		} else if t.AskID != "" && t.SupportsReplies {
			seconds := int64(14400)
			if e.ReturnAfterSeconds != nil {
				seconds = min(604800, max(60, *e.ReturnAfterSeconds))
			}
			pickup, due := e.At.Add(15*time.Minute), e.At.Add(time.Duration(seconds)*time.Second)
			t.FollowUpPickupDueAt, t.FollowUpDueAt, t.FollowUpPickedUpAt = &pickup, &due, nil
			t.followUpVersion = t.Version + 1
			t.Turn = "needs_agent"
		}
	case "decide":
		if !isHuman {
			return t, nil, Forbidden
		}
		if answered && old.Assurance == Direct {
			return t, nil, Conflict
		}
		if e.OptionID != "" {
			found := false
			for _, o := range t.Ask.Options {
				if o.ID == e.OptionID {
					found = true
					if body == "" {
						body = o.Value
						if body == "" {
							body = o.Label
						}
						ans.Text = body
					}
					break
				}
			}
			if !found {
				return t, nil, Invalid
			}
		}
		if e.ItemVerdicts != nil {
			summary, err := checkVerdicts(t.Ask.Items, e.ItemVerdicts)
			if err != nil {
				return t, nil, err
			}
			if body == "" {
				body = summary
				ans.Text = body
			}
			ans.ItemVerdicts = maps.Clone(e.ItemVerdicts)
		}
		ans.OptionID, ans.Comment = e.OptionID, e.Comment
		ans.Assurance, ans.Human = Direct, h.ID
		t.returnToHuman()
		t.Turn, t.ClosedAt, t.CloseReason = "needs_agent", &e.At, "answered"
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
	case "superseded":
		if !isAgent {
			return t, nil, Forbidden
		}
		t.ClosedAt, t.CloseReason = &e.At, kind
	case "withdraw", "resolve":
		if (kind == "withdraw") != isAgent {
			return t, nil, Forbidden
		}
		if isAgent && answered {
			return t, nil, Conflict
		}
		t.ClosedAt, t.CloseReason = &e.At, kind
	case "snooze":
		if !isHuman {
			return t, nil, Forbidden
		}
		if !e.Until.After(e.At) {
			return t, nil, Invalid
		}
		t.SnoozedUntil = &e.Until
	case "reopen", "delivery_failed":
		if kind == "delivery_failed" {
			if !isAgent || t.CloseReason != "answered" {
				return t, nil, Conflict
			}
			if e.system {
				actor = PrincipalInfo{"system", "system", "System"}
			}
		} else if !isHuman || t.ClosedAt == nil {
			return t, nil, Conflict
		}
		t.ClosedAt, t.CloseReason = nil, ""
		t.resetAnswer()
		t.returnToHuman()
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
	t.refresh(e.At)
	t.Version++
	t.Last = Entry{Kind: e.Kind, Body: body, Actor: actor, At: e.At}
	t.Entries = append(t.Entries[:len(t.Entries):len(t.Entries)], t.Last)
	if kind == "note" {
		return t, nil, nil
	}
	fx.Entry = t.Last
	return t, []Effect{fx}, nil
}

func (t *Thread) returnToHuman() {
	t.Turn = "needs_human"
	t.SnoozedUntil = nil
	t.FollowUpPickupDueAt, t.FollowUpDueAt, t.FollowUpPickedUpAt = nil, nil, nil
	t.followUpVersion = 0
}

// Historical answers remain in the journal. They cannot decide a reopened
// or revised proposal, even if the revision number is unchanged on reopen.
func (t *Thread) resetAnswer() {
	t.Answers = nil
	t.hasAnswer = false
	t.answerFloor = t.Version
}
