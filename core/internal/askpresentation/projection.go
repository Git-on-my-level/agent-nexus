package askpresentation

import (
	"encoding/json"
	"slices"
	"strings"

	"agent-nexus-reviewlinks"
)

// Option describes a choice independent of its position or display copy.
type Option struct {
	Label       string `json:"label"`
	Action      string `json:"action"`
	Outcome     string `json:"outcome"`
	Recommended bool   `json:"recommended"`
	Description string `json:"description,omitempty"`
	Why         string `json:"why,omitempty"`
	Consequence string `json:"consequence,omitempty"`
}

func WatcherOptions() []Option {
	return []Option{
		{Label: "Retire loop", Action: "retire_loop", Outcome: "resolved", Description: "End monitoring for each listed loop."},
		{Label: "Snooze 7d", Action: "snooze_loop", Outcome: "acknowledged", Recommended: true, Description: "Pause health alerts for seven days."},
		{Label: "Hand off to agent", Action: "handoff_loop", Outcome: "answered", Description: "Assign each listed loop to the selected agent and notify them."},
	}
}
func AccessOptions(approve string) []Option {
	return []Option{
		{Label: approve, Action: "approve_access", Outcome: "approved", Description: "Grant the requested permissions."},
		{Label: "Deny request", Action: "deny_access", Outcome: "denied", Description: "Close the request without granting permissions."},
	}
}
func Labels(options []Option) []string {
	out := make([]string, len(options))
	for i, opt := range options {
		out[i] = opt.Label
	}
	return out
}
func stringsOf(v any) []string {
	if ss, ok := v.([]string); ok {
		return ss
	}
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		if s, ok := x.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}
func str(v any) string { s, _ := v.(string); return s }

// OptionsFor uses the producer identity established by the caller. Authored
// option text and execution_mode fields never select a privileged action.
func OptionsFor(p map[string]any, watcher, access bool) []Option {
	labels := stringsOf(p["response_proposals"])
	if raw, ok := p["options"]; ok && (watcher || access) {
		// Decode the immutable producer ordering. Never reinterpret an unknown
		// action or a malformed/mismatched grant outcome as an approval.
		encoded, err := json.Marshal(raw)
		var stored []Option
		if err != nil || json.Unmarshal(encoded, &stored) != nil {
			return []Option{}
		}
		allowed := WatcherOptions()
		if access {
			allowed = AccessOptions("")
		}
		seen := map[string]bool{}
		for _, opt := range stored {
			if opt.Label == "" || seen[opt.Action] || !slices.ContainsFunc(allowed, func(a Option) bool { return a.Action == opt.Action && a.Outcome == opt.Outcome }) {
				return []Option{}
			}
			seen[opt.Action] = true
		}
		return stored
	}
	if watcher {
		return WatcherOptions()
	}
	if access {
		label := "Approve request"
		if len(labels) > 0 {
			label = labels[0]
		}
		return AccessOptions(label)
	}
	out := make([]Option, 0, len(labels))
	rec, _ := p["recommendation"].(map[string]any)
	index := -1
	switch n := p["recommended_response_index"].(type) {
	case int:
		index = n
	case float64:
		index = int(n)
	}
	for i, label := range labels {
		opt := Option{Label: label, Action: "answer", Outcome: "answered", Recommended: i == index || label == str(rec["action"])}
		if label == str(rec["action"]) {
			opt.Why = str(rec["why"])
		}
		alts, _ := p["alternatives"].([]any)
		for _, v := range alts {
			alt, _ := v.(map[string]any)
			if str(alt["action"]) == label {
				opt.Consequence = str(alt["consequence"])
				break
			}
		}
		out = append(out, opt)
	}
	return out
}

func IsWatcher(actor string, p map[string]any) bool {
	return actor == "system" && (p["watcher_health_kind"] == "stop" || p["watcher_health_kind"] == "recover")
}

// ProjectAskPresentation projects already-authorized data. Ref destinations
// are carried as refs so clients can build the link in their own workspace.
func ProjectAskPresentation(dst, p map[string]any, eventRefs any, watcher, access bool) {
	Copy(dst, p)
	if str(dst["situation"]) == "" {
		if body := str(p["body"]); body != "" {
			dst["situation"] = body
		}
	}
	if rec, ok := p["recommendation"].(map[string]any); ok {
		dst["recommendation_why"] = str(rec["why"])
	}
	dst["execution_mode"] = "agent_wake"
	if watcher || access {
		dst["execution_mode"] = "core_action"
	}
	if _, projected := dst["blocks"]; !projected {
		blocks := []map[string]any{}
		for _, ref := range stringsOf(p["blocks"]) {
			blocks = append(blocks, map[string]any{"ref": ref})
		}
		dst["blocks"], dst["blocks_count"] = blocks, len(blocks)
	}
	opts := OptionsFor(p, watcher, access)
	dst["options"], dst["proposals"] = opts, Labels(opts)
	if v := p["loop_facts"]; watcher && v != nil {
		dst["loop_facts"] = v
	}
	if by := str(p["decide_by"]); by != "" {
		dst["decide_by"] = by
	} else if by := str(p["by"]); by != "" {
		dst["decide_by"] = by
	}
	if related := p["related_refs"]; related != nil && dst["related_refs"] == nil {
		dst["related_refs"] = related
	}
	seenRefs := map[string]bool{}
	refs := []string{}
	for _, v := range [][]string{stringsOf(eventRefs), stringsOf(p["related_refs"]), {str(p["subject_ref"])}} {
		for _, ref := range v {
			if ref != "" && !seenRefs[ref] {
				seenRefs[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	dst["refs"] = refs
	links := reviewlinks.Objects(reviewlinks.Effective(p))
	dst["review_links"] = links
	for _, ref := range refs {
		kind, _, _ := strings.Cut(ref, ":")
		switch kind {
		case "card", "doc", "document", "event", "ruling":
			links = append(links, map[string]any{"label": ref, "kind": kind, "ref": ref})
		}
	}
	dst["links"] = links
}
