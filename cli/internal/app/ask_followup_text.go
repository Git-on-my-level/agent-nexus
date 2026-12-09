package app

import (
	"fmt"
	"strings"

	"agent-nexus-cli/internal/output"
)

// askFollowupText renders the latest human reply on a still-open ask (from
// /agent-inbox/asks or brief.v1 your_asks) as one fact line, plus the exact
// reply command when the item names its inbox thread. Both are empty when
// the ask has no follow-up.
func askFollowupText(item map[string]any) (line, reply string) {
	latest := asMap(item["latest_human_reply"])
	if latest == nil {
		return "", ""
	}
	count := intValue(item["human_replies_count"])
	if count == 0 {
		count = len(asSlice(item["human_replies"]))
	}
	who := firstNonEmpty(anyString(latest["actor_display"]), anyString(latest["actor_id"]))
	line = fmt.Sprintf("followup from=%q at=%s", who, anyString(latest["at"]))
	if count > 1 {
		line += fmt.Sprintf(" replies=%d", count)
	}
	line += fmt.Sprintf(" text=%q", awaitFollowupExcerpt(anyString(latest["text"])))
	if ref := askFollowupThreadRef(item); ref != "" {
		reply = "anx reply " + ref + " \"<message>\""
	}
	return line, reply
}

// askFollowupThreadRef is the thread:<id> to reply on: the item's inbox
// thread, else the ask's own thread (an ask opens a thread keyed by its id).
func askFollowupThreadRef(item map[string]any) string {
	if ref := strings.TrimSpace(anyString(item["inbox_thread_ref"])); ref != "" {
		return ref
	}
	for _, key := range []string{"ask_id", "event_ref"} {
		if id := strings.TrimPrefix(strings.TrimSpace(anyString(item[key])), "event:"); id != "" {
			return "thread:" + id
		}
	}
	return ""
}

// askFollowupWarnings flags each listed open ask a human replied to, with
// the reply command, so the text projection shows it as one clear line.
// Bounded by the page; asks without follow-ups add nothing.
func askFollowupWarnings(items []any) []output.Warning {
	var out []output.Warning
	for _, raw := range items {
		item := asMap(raw)
		if anyString(item["status"]) != "open" {
			continue
		}
		line, reply := askFollowupText(item)
		if line == "" {
			continue
		}
		message := anyString(item["ask_id"]) + " " + line
		if reply != "" {
			message += "; answer with " + reply
		}
		out = append(out, output.Warning{Code: "ask_followup", Message: message})
	}
	return out
}
