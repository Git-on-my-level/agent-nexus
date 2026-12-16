package app

import (
	"fmt"
	"strings"
)

// renderOrientText renders brief.v1 as a few lines an agent can act on:
// who it is, what was answered for it, what waits on a human, its
// initiatives against their promises, and one next command.
func renderOrientText(brief map[string]any, identity string) string {
	var b strings.Builder
	principal := asMap(brief["principal"])
	if identity == "" {
		identity = firstNonEmpty(anyString(principal["display"]), anyString(principal["id"]))
	}
	fmt.Fprintf(&b, "you: %s\n", identity)
	renderOrientAskPolicy(&b, brief)
	if raw, present := brief["grants"]; present {
		grants := stringList(raw)
		if len(grants) == 0 {
			b.WriteString("grants: none\n")
		}
		for _, grant := range grants {
			queue := "Access"
			if strings.HasPrefix(grant, "asks.") {
				queue = "Decide"
			}
			fmt.Fprintf(&b, "grant: %s queue=%s\n", grant, queue)
		}
	}

	if budget := asMap(brief["initiative_budget"]); budget != nil {
		suffix := ""
		if asBool(budget["truncated"]) {
			suffix = "+"
		}
		fmt.Fprintf(&b, "initiatives %d%s/%d\n", intValue(budget["count"]), suffix, intValue(budget["target"]))
	}
	if fact := asMap(brief["over_target"]); fact != nil {
		fmt.Fprintf(&b, "over_target count=%d target=%d\n", intValue(fact["count"]), intValue(fact["target"]))

	}
	for _, raw := range asSlice(brief["loops"]) {
		item := asMap(raw)
		b.WriteString(formatOrientInitiativeLine("loops:", item) + "\n")
	}
	for _, raw := range asSlice(brief["next_actions"]) {
		a := asMap(raw)
		if argv := stringList(a["argv"]); len(argv) > 0 {
			fmt.Fprintf(&b, "next %s\n", strings.Join(argv, " "))
		}
	}

	if brief["upkeep_view"] == true {
		b.WriteString("upkeep: none\n")
	}
	answered := asSlice(brief["answered_for_you"])
	if len(answered) == 0 {
		b.WriteString("answered for you:  none\n")
	}
	for _, raw := range answered {
		item := asMap(raw)
		line := fmt.Sprintf("answered for you:  %s %q → %q", briefShortRef(item), anyString(item["title"]), anyString(item["answer"]))
		if item["followed_recommendation"] == false {
			line += " (not your recommendation)"
		}
		if item["session_origin"] == "other_session" {
			line += " (another session's ask)"
		}
		b.WriteString(line + "\n")
	}
	b.WriteString(orientReturned(brief))
	if open := asSlice(brief["open_asks"]); len(open) > 0 {
		suffix := ""
		if asBool(asMap(brief["truncated"])["open_asks"]) {
			suffix = "+ (more than listed)"
		}
		fmt.Fprintf(&b, "open asks for humans:  %d%s\n", len(open), suffix)
	}
	waiting := asSlice(brief["your_asks"])
	followupNext := ""
	if len(waiting) == 0 {
		b.WriteString("waiting on human:  none\n")
	}
	for _, raw := range waiting {
		item := asMap(raw)
		line := fmt.Sprintf("waiting on human:  %s %q", briefShortRef(item), anyString(item["title"]))
		if age := briefSeconds(item["age_seconds"]); age > 0 {
			line += " " + compactDuration(age)
		}
		if by := anyString(item["decide_by"]); by != "" {
			line += " · by " + briefDay(by)
		}
		if over := briefSeconds(item["overdue_for_seconds"]); over > 0 {
			line += " · overdue " + compactDuration(over)
		}
		if n := briefSeconds(item["blocks_count"]); n > 0 {
			line += fmt.Sprintf(" · blocks %d", n)
		}
		b.WriteString(line + "\n")
		// A human replied on this open ask; answering it comes first.
		if followup, reply := askFollowupText(item); followup != "" {
			b.WriteString("  " + followup + "\n")
			if reply != "" {
				b.WriteString("  reply: " + reply + "\n")
				if followupNext == "" {
					followupNext = reply
				}
			}
		}
	}
	initiatives := asSlice(brief["initiatives"])
	agentReader := strings.EqualFold(anyString(principal["kind"]), "agent")
	var yours, workspace []map[string]any
	for _, raw := range initiatives {
		item := asMap(raw)
		if !agentReader || orientInitiativeIsYours(item, principal) {
			yours = append(yours, item)
		} else {
			workspace = append(workspace, item)
		}
	}
	if len(yours) == 0 {
		b.WriteString("your initiatives:  none\n")
	}
	next := followupNext
	for _, item := range yours {
		ref := anyString(item["ref"])
		state := anyString(item["state"])
		b.WriteString(formatOrientInitiativeLine("your initiatives:", item) + "\n")
		if next == "" {
			switch state {
			case "past_promise":
				next = "anx note " + ref + " --evidence <ref> --next <date> \"<what>\""
			case "no_promise":
				next = "anx note " + ref + " --next <date> \"<what>\""
			}
		}
	}
	for _, item := range workspace {
		b.WriteString(formatOrientInitiativeLine("workspace:", item) + "\n")
	}
	for _, raw := range asSlice(brief["daily_digest"]) {
		item := asMap(raw)
		reason := strings.ReplaceAll(anyString(item["reason"]), "_", " ")
		if reason == "default promise lapsed" {
			reason = "default promise elapsed"
		}
		fmt.Fprintf(&b, "daily digest:  %s %q · %s\n", anyString(item["ref"]), anyString(item["title"]), reason)
	}
	if next == "" {
		// Answer read state is shared across this agent's sessions, so only an
		// answer to this session's own ask is suggested for marking read.
		for _, raw := range answered {
			if item := asMap(raw); item["session_origin"] == "this_session" {
				next = "anx inbox read " + anyString(item["ask_id"])
				break
			}
		}
		if next == "" && len(answered) > 0 {
			next = "anx inbox list --unread"
		}
	}
	if next == "" {
		next = "anx work list"
	}
	b.WriteString("next: " + next + "\n")
	return b.String()
}

func formatOrientInitiativeLine(heading string, item map[string]any) string {
	ref := anyString(item["ref"])
	line := fmt.Sprintf("%s  %s  %s", heading, strings.TrimPrefix(ref, "card:"), briefStateLabel(item))
	if moves := briefSeconds(item["promise_moves"]); moves > 0 {
		line += fmt.Sprintf(" · moved %d×", moves)
	}
	if asMap(item["possibly_moot"])["flagged"] == true {
		line += " · possibly moot"
	}
	return line + orientMeasure(item)
}

// activeOrientLoops drops finished loops: orient lists the loops still
// running. The brief keeps recently finished ones for the web surface.
func activeOrientLoops(loops []any) []any {
	out := make([]any, 0, len(loops))
	for _, raw := range loops {
		row := asMap(raw)
		switch strings.ToLower(firstNonEmpty(anyString(row["placement"]), anyString(row["state"]), anyString(row["status"]))) {
		case "done", "cancelled", "canceled":
			continue
		}
		out = append(out, raw)
	}
	return out
}
