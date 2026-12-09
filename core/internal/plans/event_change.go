package plans

// EventChange preserves the report facts that previously needed both complete
// plan snapshots. It uses the authored statuses, as the old report did.
type EventChange struct {
	Done        int    `json:"done"`
	NewlyDone   int    `json:"newly_done"`
	Total       int    `json:"total"`
	DueChanged  bool   `json:"due_changed,omitempty"`
	Due         string `json:"due,omitempty"`
	HadPrevious bool   `json:"had_previous,omitempty"`
}

func SummarizeEventChange(old, current Plan) EventChange {
	change := EventChange{Total: len(current.Steps), HadPrevious: old.Steps != nil}
	previous := make(map[string]Step, len(old.Steps))
	for _, step := range old.Steps {
		previous[step.ID] = step
	}
	for _, step := range current.Steps {
		before := previous[step.ID]
		if step.Status == "done" {
			change.Done++
			if before.Status != "done" {
				change.NewlyDone++
			}
		}
		if step.Due != before.Due {
			change.DueChanged = true
			change.Due = step.Due
		}
	}
	return change
}
