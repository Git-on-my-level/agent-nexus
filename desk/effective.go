package desk

import "time"

func Effective(answers []Answer) (best Answer, ok bool) {
	for _, a := range answers {
		if !ok || a.Assurance > best.Assurance || a.Assurance == best.Assurance && a.At.Before(best.At) {
			best, ok = a, true
		}
	}
	return
}

func (t Thread) overdue(now time.Time) string {
	if t.ClosedAt != nil || t.AskID == "" || t.Turn != "needs_agent" {
		return ""
	}
	if t.FollowUpPickedUpAt == nil && t.FollowUpPickupDueAt != nil && !now.Before(*t.FollowUpPickupDueAt) {
		return "not_picked_up"
	}
	if t.FollowUpDueAt != nil && !now.Before(*t.FollowUpDueAt) {
		return "no_answer"
	}
	return ""
}
func (t *Thread) refresh(now time.Time) {
	t.OverdueReason = t.overdue(now)
	t.Expired = t.AskID != "" && t.ClosedAt == nil && !t.hasAnswer && len(t.Answers) == 0 && t.Ask.ExpiresAt != nil && !now.Before(*t.Ask.ExpiresAt)
}

type Mailbox string

func (t Thread) Mailbox(now time.Time) Mailbox {
	switch {
	case t.ClosedAt != nil:
		return "done"
	case t.AskID == "":
		return "fyi"
	case t.SnoozedUntil != nil && t.SnoozedUntil.After(now):
		return "snoozed"
	case t.Turn == "needs_human" || t.overdue(now) != "":
		return "inbox"
	}
	return "waiting"
}
