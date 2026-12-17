package primitives

import (
	"testing"
	"time"
)

// P2: a System recovery ask addressed to one human is listed in every human
// reader's inbox mailbox, so it is never an open ask absent from all mailboxes.
func TestSystemRecoveryAskIsListedForHumanReaders(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	watcherLoopFixture(t, s, ctx, now)
	watcherStep(t, s, ctx, now.Add(2*time.Hour))
	for _, reader := range []string{"human", "other"} {
		got, _, err := s.ListInboxThreads(ctx, InboxThreadListFilter{ReaderActorID: reader, Mailbox: "inbox", Limit: 20})
		if err != nil || len(got) != 1 || got[0].OpenProposalEventID == "" {
			t.Fatalf("%s inbox = %+v (%v), want the recovery ask", reader, got, err)
		}
		// A listed row must open: detail and actions read through the
		// readable predicate.
		if _, err := s.GetInboxThreadReadable(ctx, got[0].ThreadID, reader); err != nil {
			t.Fatalf("%s cannot open the listed recovery ask: %v", reader, err)
		}
	}
	// Agents keep the recipient-addressed view.
	got, _, err := s.ListInboxThreads(ctx, InboxThreadListFilter{ReaderActorID: "placer", Mailbox: "inbox", Limit: 20})
	if err != nil || len(got) != 0 {
		t.Fatalf("agent inbox = %+v (%v)", got, err)
	}
}
