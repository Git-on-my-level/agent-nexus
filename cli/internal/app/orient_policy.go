package app

import (
	"fmt"
	"strings"
)

func renderOrientAskPolicy(b *strings.Builder, brief map[string]any) {
	if p := asMap(brief["ask_policy"]); p != nil {
		lint := asMap(p["lint"])
		rules := asMap(p["rules"])
		ask := asMap(rules["ask"])
		fmt.Fprintf(b, "ask policy v%d lint=%s digest=%s\n", intValue(p["version"]), anyString(lint["mode"]), anyString(p["digest"]))
		if day := anyString(lint["enforce_after"]); day != "" {
			fmt.Fprintf(b, "ask policy enforcement starts %s\n", day)
		}
		fmt.Fprintf(b, "ask policy required=%q review_links=%s max_words=%d max_title=%d\n",
			strings.Join(stringList(ask["require"]), ","), anyString(asMap(ask["review_link"])["required_for"]), intValue(ask["max_words"]), intValue(ask["max_title_chars"]))
		fmt.Fprintf(b, "ask policy auto_resolve=%s\n", anyString(asMap(rules["rulings"])["auto_resolve"]))
		if notes := anyString(p["notes_md"]); notes != "" {
			fmt.Fprintf(b, "ask policy workspace notes=%q\n", strings.Join(strings.Fields(notes), " "))
		}
	}
	for _, raw := range asSlice(brief["skipped_signals"]) {
		item := asMap(raw)
		fmt.Fprintf(b, "recently skipped %s kind=%q reason=%q\n", anyString(item["ask_ref"]), anyString(item["title_key"]), anyString(item["reason"]))
	}
	for _, raw := range asSlice(brief["rulings_for_you"]) {
		item := asMap(raw)
		fmt.Fprintf(b, "ruling for you %s effect=%s %q", anyString(item["ref"]), anyString(item["effect"]), anyString(item["summary"]))
		if notice := anyString(item["notice"]); notice != "" {
			fmt.Fprintf(b, " notice=%q", notice)
		}
		fmt.Fprintln(b)
	}
}
