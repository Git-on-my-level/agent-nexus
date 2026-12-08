package primitives

// briefRollupChildCap is the summary-mode child page. Full rollups stay at the
// hierarchy cap of 200.
const briefRollupChildCap = 10

// enrichBriefHierarchy attaches stored children, then compacts each rollup when
// the reader asked for summary. Full mode leaves the tree unchanged.
func enrichBriefHierarchy(b *briefBuild, cards []map[string]any) error {
	if err := b.s.EnrichWorkHierarchy(b.groupingContext(), cards, b.reader.ActorID, b.reader.human(), b.now); err != nil {
		return err
	}
	if !b.reader.RollupSummary {
		return nil
	}
	for _, item := range cards {
		if rollup, ok := item["rollup"].(*WorkRollup); ok {
			summarizeBriefRollup(rollup)
		}
	}
	return nil
}

// summarizeBriefRollup keeps the scalar counts and at most 10 children.
// past_promise rows come first, then needs_viewer, then the existing order.
// Nested rollups are dropped. Workstreams are emptied. has_more is set when
// any row was dropped, and an already-true has_more stays true.
func summarizeBriefRollup(r *WorkRollup) {
	if r == nil {
		return
	}
	ordered := partitionBriefChildren(r.Children)
	dropped := r.HasMore || len(r.Workstreams) > 0 || len(ordered) > briefRollupChildCap
	if len(ordered) > briefRollupChildCap {
		ordered = ordered[:briefRollupChildCap]
	}
	for i := range ordered {
		ordered[i].Rollup = nil
	}
	if ordered == nil {
		ordered = []WorkChild{}
	}
	r.Children = ordered
	r.Workstreams = []WorkChild{}
	r.HasMore = dropped
}

func partitionBriefChildren(in []WorkChild) []WorkChild {
	if len(in) == 0 {
		return []WorkChild{}
	}
	past := make([]WorkChild, 0, len(in))
	needs := make([]WorkChild, 0)
	rest := make([]WorkChild, 0)
	for _, child := range in {
		switch {
		case child.PastPromise:
			past = append(past, child)
		case child.NeedsViewer:
			needs = append(needs, child)
		default:
			rest = append(rest, child)
		}
	}
	out := append(past, needs...)
	return append(out, rest...)
}
