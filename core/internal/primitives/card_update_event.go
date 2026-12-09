package primitives

import (
	"agent-nexus-core/internal/carddelta"
	"agent-nexus-core/internal/plans"
	"context"
	"encoding/json"
)

type cardUpdateProvenance struct {
	legacy   map[string]any
	previous map[string]any
}

// workPatchEvent excludes replacement lists from the inline event. The
// canonical card mutation still takes the original replacement patch.
func workPatchEvent(previous, patch map[string]any) (map[string]any, cardUpdateProvenance, error) {
	scalars := cloneMap(patch)
	priorPatch := cloneMap(patch)
	deltas := map[string]carddelta.List{}
	for _, field := range []string{"source_refs", "labels", "roles", "blockers", "relations", "executions"} {
		value, ok := patch[field]
		if !ok {
			continue
		}
		delta, err := carddelta.Between(previous[field], value)
		if err != nil {
			return nil, cardUpdateProvenance{}, err
		}
		delete(scalars, field)
		priorPatch[field] = previous[field]
		deltas[field] = delta
	}
	payload := map[string]any{"changed_fields": []string{"work_annotations"}}
	if plan, ok := patch["plan"].(map[string]any); ok {
		if steps, ok := plan["steps"].([]any); ok {
			previousPlan := workMap(previous["plan"])
			delta, err := carddelta.Between(previousPlan["steps"], steps)
			if err != nil {
				return nil, cardUpdateProvenance{}, err
			}
			scalarPlan := cloneMap(plan)
			delete(scalarPlan, "steps")
			scalars["plan"] = scalarPlan
			priorPatch["plan"] = previous["plan"]
			deltas["work_metadata.plan.steps"] = delta
			// Legacy patch annotation reports took only the new plan snapshot.
			payload["plan_activity"] = plans.SummarizeEventChange(plans.Plan{}, eventPlan(plan))
		}
	}
	if len(scalars) != 0 {
		payload["patch"] = scalars
	}
	if len(deltas) == 0 {
		return payload, cardUpdateProvenance{}, nil
	}
	payload["list_deltas"] = deltas
	return payload, cardUpdateProvenance{
		legacy: map[string]any{"patch": patch}, previous: map[string]any{"patch": priorPatch},
	}, nil
}

// AppendBoardCardUpdate compacts lists in the board lifecycle event. Legacy
// board events indexed both sides of changed lists and the current related
// refs even for scalar edits. Retain that ownership through the manifest.
func (s *Store) AppendBoardCardUpdate(ctx context.Context, actor string, event map[string]any) (map[string]any, error) {
	payload := workMap(event["payload"])
	legacy := cloneMap(payload)
	deltas := map[string]carddelta.List{}
	for _, field := range []string{"assignee_refs", "related_refs", "resolution_refs", "definition_of_done"} {
		value, ok := payload[field]
		if !ok {
			continue
		}
		previous, changed := payload["previous_"+field]
		if !changed {
			continue
		}
		// Report lifecycle filtering uses the current related refs even when
		// this edit changes them. Keep that snapshot alongside the delta.
		if field != "related_refs" {
			delete(payload, field)
		}
		delete(payload, "previous_"+field)
		delta, err := carddelta.Between(previous, value)
		if err != nil {
			return nil, err
		}
		deltas[field] = delta
	}
	if len(deltas) != 0 {
		var changed []string
		for _, field := range anyStringSlice(payload["changed_fields"]) {
			if _, compact := deltas[field]; !compact {
				changed = append(changed, field)
			}
		}
		payload["changed_fields"] = changed
		payload["list_deltas"] = deltas
	}
	if len(deltas) == 0 {
		legacy = nil
	}
	return s.appendEvent(ctx, actor, event, cardUpdateProvenance{legacy: legacy})
}

func eventPlan(value any) plans.Plan {
	raw, _ := json.Marshal(value)
	var p plans.Plan
	_ = json.Unmarshal(raw, &p)
	return p
}

func insertPlanUpdateEvent(ctx context.Context, tx *accessTx, actor string, card map[string]any, summary string, old, next plans.Plan, legacy map[string]any) error {
	delta, err := carddelta.Between(old.Steps, next.Steps)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"changed_fields": []string{"plan"},
		"list_deltas":    map[string]carddelta.List{"plan.steps": delta},
		"plan_activity":  plans.SummarizeEventChange(old, next),
	}
	return insertWorkEventWithManifest(ctx, tx, actor, card, "card_updated", summary, payload, cardUpdateProvenance{legacy: legacy})
}
