package app

import "testing"

// P7: orient lists running loops only; a finished loop the brief keeps for
// the web surface does not clutter the agent's active loops.
func TestActiveOrientLoopsDropsFinishedLoops(t *testing.T) {
	got := activeOrientLoops([]any{
		map[string]any{"ref": "card:running", "state": "moving", "placement": "in_progress"},
		map[string]any{"ref": "card:finished", "state": "done", "placement": "done"},
		map[string]any{"ref": "card:cancelled", "placement": "cancelled"},
		map[string]any{"ref": "card:backlog", "state": "moving", "placement": "backlog"},
	})
	if len(got) != 2 || asMap(got[0])["ref"] != "card:running" || asMap(got[1])["ref"] != "card:backlog" {
		t.Fatalf("loops = %v", got)
	}
}
