package server

import (
	"context"
	"errors"
	"strings"

	"agent-nexus-core/internal/askpresentation"
	"agent-nexus-core/internal/primitives"
)

// Select only from the immutable source ask. For access decisions the
// server-owned request row establishes the type, including pre-options asks.
var errOptionSource = errors.New("failed to read proposal type")

func selectInboxOption(ctx context.Context, opts handlerOptions, event, p map[string]any, r *inboxRespondRequest) (bool, error) {
	watcher := askpresentation.IsWatcher(anyString(event["actor_id"]), p)
	access := false
	if p["kind"] == "review" && p["request_id"] != nil {
		if store, ok := opts.primitiveStore.(*primitives.Store); ok {
			_, err := store.AccessRequestForEvent(ctx, anyString(event["id"]))
			if err != nil && !errors.Is(err, primitives.ErrNotFound) {
				return false, errors.Join(errOptionSource, err)
			}
			access = err == nil
		}
	}
	core := watcher || access
	options := askpresentation.OptionsFor(p, watcher, access)
	index := -1
	if r.ProposalIndex != nil && watcher && p["options"] == nil && r.Action == "" {
		return core, errors.New("this watcher proposal predates typed options; select it by action")
	}
	if r.ProposalIndex != nil {
		index = *r.ProposalIndex
		if index < 0 || index >= len(options) {
			return core, errors.New("proposal_index is outside the proposal options")
		}
	}
	if core || r.Action != "" {
		outcome := r.Outcome
		if access && outcome == "rejected" {
			outcome = "denied"
		}
		// Shipped Inbox UI sends generic outcome="answered" alongside an
		// explicit proposal_index or action. Treat it as non-constraining so
		// the chosen typed option supplies its outcome, while still rejecting
		// any conflicting specific outcome (e.g. Deny + outcome="approved").
		if outcome == "answered" && (index >= 0 || r.Action != "") {
			outcome = ""
		}
		matches := 0
		var choice askpresentation.Option
		for i, opt := range options {
			if (index >= 0 && index != i) || (r.Action != "" && r.Action != opt.Action) || (outcome != "" && outcome != opt.Outcome) {
				continue
			}
			// Legacy respond clients submit the option text with their outcome.
			if index < 0 && r.Action == "" && outcome == "" && opt.Label != strings.TrimSpace(r.ResponseText) {
				continue
			}
			choice = opt
			matches++
		}
		if matches != 1 {
			return core, errors.New("select one valid option with matching action and outcome")
		}
		for _, other := range options {
			if strings.TrimSpace(r.ResponseText) == other.Label && other.Action != choice.Action {
				return core, errors.New("response_text contradicts selected option")
			}
		}
		r.Action, r.Outcome = choice.Action, choice.Outcome
		if r.Outcome == "denied" {
			r.Outcome = "rejected"
		} // persisted response event enum
		if r.ResponseText == "" || index >= 0 {
			r.ResponseText = choice.Label
		}
	} else if index >= 0 {
		r.ResponseText = options[index].Label
		if r.Outcome == "" {
			r.Outcome = options[index].Outcome
		}
	}
	if r.HandoffActorID != "" || r.NotifyActorID != "" || r.Action == "handoff_loop" {
		if r.Action != "handoff_loop" {
			return core, errors.New("handoff_actor_id only applies to handoff_loop")
		}
		target := ""
		for _, raw := range []string{r.HandoffActorID, r.NotifyActorID} {
			id := strings.TrimPrefix(strings.TrimSpace(raw), "actor:")
			if target != "" && id != "" && id != target {
				return core, errors.New("conflicting handoff actors")
			}
			if id != "" {
				target = id
			}
		}
		if target == "" {
			target = strings.TrimPrefix(strings.TrimSpace(r.NotifyTargetActorID), "actor:")
		}
		if target == "" {
			return core, errors.New("handoff_actor_id is required for handoff_loop")
		}
		r.HandoffActorID = target
	}
	if note := strings.TrimSpace(r.Note); note != "" {
		r.ResponseText = strings.TrimSpace(r.ResponseText + "\n\n" + note)
	}
	return core, nil
}
