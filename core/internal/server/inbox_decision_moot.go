package server

import (
	"context"
	"log"
	"strconv"

	"agent-nexus-core/internal/primitives"
)

// decisionMootStore finds open asks overtaken by a decision made elsewhere:
// a newer human decision note on the subject card (subject_decided) or a
// newer active ruling citing the ask (linked_ruling).
type decisionMootStore interface {
	DecisionMoot(ctx context.Context, candidates []primitives.DecisionMootCandidate) (map[string]primitives.PossiblyMoot, error)
}

// annotateInboxDecisionMoot merges decision evidence into possibly_moot on
// open inbox asks, beside any linked-source flag. The flag is evidence only;
// a failed lookup leaves the page as it was rather than failing the read.
func annotateInboxDecisionMoot(ctx context.Context, opts handlerOptions, items []map[string]any) {
	store, ok := opts.primitiveStore.(decisionMootStore)
	if !ok || len(items) == 0 {
		return
	}
	candidates := make([]primitives.DecisionMootCandidate, 0, len(items))
	for i, item := range items {
		if inboxAskCompleted(item) || !inboxAskKind(item) {
			continue
		}
		ask := firstNonEmptyString(anyString(item["request_event_ref"]), anyString(item["source_event_ref"]))
		candidates = append(candidates, primitives.DecisionMootCandidate{Key: strconv.Itoa(i), AskID: ask, SubjectRef: anyString(item["subject_ref"])})
	}
	flags, err := store.DecisionMoot(ctx, candidates)
	if err != nil {
		log.Printf("anx-core: inbox decision moot unavailable: %s", serverFaultClass(err))
		return
	}
	for key, flag := range flags {
		i, err := strconv.Atoi(key)
		if err != nil || i >= len(items) {
			continue
		}
		base, _ := items[i]["possibly_moot"].(primitives.PossiblyMoot)
		items[i]["possibly_moot"] = primitives.MergePossiblyMoot(base, flag)
	}
}

// inboxThreadDecisionMoot reads decision evidence for threads with an open
// proposal, keyed by thread id, for GET /inbox/threads summaries. A subject
// is required only for subject_decided; linked_ruling matches the ask event
// alone, including an ask that names no subject.
func inboxThreadDecisionMoot(ctx context.Context, opts handlerOptions, threads []primitives.InboxThreadState) map[string]primitives.PossiblyMoot {
	store, ok := opts.primitiveStore.(decisionMootStore)
	if !ok {
		return nil
	}
	candidates := []primitives.DecisionMootCandidate{}
	for _, st := range threads {
		if st.OpenProposalEventID != "" {
			candidates = append(candidates, primitives.DecisionMootCandidate{Key: st.ThreadID, AskID: st.OpenProposalEventID, SubjectRef: st.SubjectRef})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	flags, err := store.DecisionMoot(ctx, candidates)
	if err != nil {
		log.Printf("anx-core: inbox thread decision moot unavailable: %s", serverFaultClass(err))
		return nil
	}
	return flags
}
