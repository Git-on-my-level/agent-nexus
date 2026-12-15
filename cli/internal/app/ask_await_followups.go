package app

import (
	"fmt"
	"strings"
)

// awaitFollowups tracks human replies on an open ask during anx await. A
// reply is new once: whether it arrives as an SSE followup event or only in
// a later outcome (for example across a reconnect).
type awaitFollowups struct {
	target   string
	threadID string
	seen     map[string]bool
	pending  []map[string]any
}

func newAwaitFollowups(target string, outcome map[string]any) *awaitFollowups {
	f := &awaitFollowups{target: target, seen: map[string]bool{}}
	f.observeOutcome(outcome)
	return f
}

// observeOutcome records every reply listed on an open outcome.
func (f *awaitFollowups) observeOutcome(outcome map[string]any) {
	if ref := anyString(outcome["inbox_thread_ref"]); ref != "" {
		f.threadID = ref
	}
	replies, _ := outcome["human_replies"].([]any)
	for _, raw := range replies {
		if reply, ok := raw.(map[string]any); ok {
			f.observe(reply)
		}
	}
}

// observe records one reply (an SSE followup payload or an outcome entry).
func (f *awaitFollowups) observe(reply map[string]any) {
	id := anyString(reply["event_id"])
	if id == "" || f.seen[id] {
		return
	}
	f.seen[id] = true
	if ref := anyString(reply["inbox_thread_ref"]); ref != "" {
		f.threadID = ref
	}
	out := map[string]any{}
	for k, v := range reply {
		out[k] = v
	}
	if f.threadID != "" {
		out["inbox_thread_ref"] = f.threadID
	}
	if anyString(out["ask_id"]) == "" {
		out["ask_id"] = f.target
	}
	f.pending = append(f.pending, out)
}

func formatAwaitFollowupNotice(reply map[string]any, earlier bool) string {
	lead := "followup"
	if earlier {
		lead = "followup earlier=true"
	}
	who := firstNonEmpty(anyString(reply["actor_display"]), anyString(reply["actor_id"]))
	line := fmt.Sprintf("%s ask=%s from=%q at=%s text=%q\n", lead, anyString(reply["ask_id"]), who, anyString(reply["at"]), awaitFollowupExcerpt(anyString(reply["text"])))
	if ref := anyString(reply["inbox_thread_ref"]); ref != "" {
		line += "next " + agentReplyUsage(ref) + "\n"
	}
	return line
}

// noticeAwaitFollowup prints one concise text-mode notice on stderr; stdout
// keeps only the final result and exit codes are unchanged.
func (a *App) noticeAwaitFollowup(reply map[string]any, earlier bool) {
	if a == nil || a.Stderr == nil {
		return
	}
	a.writeOutput(a.Stderr, formatAwaitFollowupNotice(reply, earlier))
}

func awaitFollowupExcerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 280 {
		return string(runes[:279]) + "…"
	}
	return text
}

// awaitFollowupResult is the --stop-on-followup result: the ask is still
// open (exit 0) and the replies say what the human added.
func awaitFollowupResult(target string, replies []map[string]any) *commandResult {
	latest := replies[len(replies)-1]
	out := map[string]any{"ask_id": target, "status": "open", "stopped_on": "followup", "followup": latest, "followups": replies}
	res := &commandResult{Data: out}
	if ref := anyString(latest["inbox_thread_ref"]); ref != "" {
		out["inbox_thread_ref"] = ref
		res.NextActions = append(res.NextActions,
			action("Ask for human input", "anx", "reply", ref, "<message>", "--ask"),
			action("Post progress", "anx", "reply", ref, "<message>", "--update"),
			action("Resolve the thread", "anx", "reply", ref, "<message>", "--resolve"),
		)
	}
	return res
}
