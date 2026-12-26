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

type Mailbox string

func (t Thread) Mailbox(now time.Time) Mailbox {
	switch {
	case t.ClosedAt != nil:
		return "done"
	case t.SnoozedUntil != nil && t.SnoozedUntil.After(now):
		return "snoozed"
	case t.Turn == "needs_human":
		return "inbox"
	}
	return "waiting"
}
