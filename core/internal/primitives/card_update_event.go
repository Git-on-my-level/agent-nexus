package primitives

import (
	"agent-nexus-core/internal/carddelta"
	"agent-nexus-core/internal/plans"
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Build the original, immutable authorization inputs separately from the
// inline change. Existing authorization graphs follow one reference to an
// immutable manifest and share its unchanged branches across events.
func storeCardUpdateManifest(ctx context.Context, tx *accessTx, legacyLists map[string]any) (string, error) {
	raw, err := json.Marshal(legacyLists)
	if err != nil {
		return "", err
	}
	type node struct {
		ID    string   `json:"id"`
		Atoms []string `json:"atoms"`
	}
	nodes := []node{}
	addNode := func(atoms []string) string {
		if len(atoms) == 0 {
			return ""
		}
		data, _ := json.Marshal(atoms)
		sum := sha256.Sum256(data)
		id := "$anx-card-update$:" + hex.EncodeToString(sum[:])
		nodes = append(nodes, node{ID: id, Atoms: atoms})
		return id
	}
	// A fixed hash partition keeps the same subtrees when an atom is inserted
	// or deleted. Keep groups small without a row per short, shared atom.
	var buckets [256][]string
	for _, atom := range resourceaccess.StructuredReferenceAtoms(string(raw)) {
		slot := sha256.Sum256([]byte(atom))[0]
		buckets[slot] = append(buckets[slot], atom)
	}
	var level [256]string
	for i, atoms := range buckets {
		level[i] = addNode(atoms)
	}
	for n := len(level); n > 1; n /= 2 {
		for i := 0; i < n; i += 2 {
			left, right := level[i], level[i+1]
			switch {
			case left == "":
				level[i/2] = right
			case right == "":
				level[i/2] = left
			default:
				level[i/2] = addNode([]string{left, right})
			}
		}
	}
	values, err := json.Marshal(nodes)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO card_update_manifest_nodes(id,atoms_json)
SELECT json_extract(value,'$.id'),json_extract(value,'$.atoms')
FROM json_each(?) WHERE true ON CONFLICT(id) DO NOTHING`, string(values))
	return level[0], err
}

// workPatchEvent excludes replacement lists from the inline event. The
// canonical card mutation still takes the original replacement patch.
func workPatchEvent(previous, patch map[string]any) (map[string]any, map[string]any, error) {
	scalars := cloneMap(patch)
	deltas := map[string]carddelta.List{}
	for _, field := range []string{"source_refs", "labels", "roles", "blockers", "relations", "executions"} {
		value, ok := patch[field]
		if !ok {
			continue
		}
		delta, err := carddelta.Between(previous[field], value)
		if err != nil {
			return nil, nil, err
		}
		delete(scalars, field)
		deltas[field] = delta
	}
	payload := map[string]any{"changed_fields": []string{"work_annotations"}}
	if plan, ok := patch["plan"].(map[string]any); ok {
		if steps, ok := plan["steps"].([]any); ok {
			previousPlan := workMap(previous["plan"])
			delta, err := carddelta.Between(previousPlan["steps"], steps)
			if err != nil {
				return nil, nil, err
			}
			scalarPlan := cloneMap(plan)
			delete(scalarPlan, "steps")
			if len(scalarPlan) == 0 {
				delete(scalars, "plan")
			} else {
				scalars["plan"] = scalarPlan
			}
			deltas["plan.steps"] = delta
			// Legacy patch annotation reports took only the new plan snapshot.
			payload["plan_activity"] = plans.SummarizeEventChange(plans.Plan{}, eventPlan(plan))
		}
	}
	if len(scalars) != 0 {
		payload["patch"] = scalars
	}
	if len(deltas) == 0 {
		return payload, nil, nil
	}
	payload["list_deltas"] = deltas
	return payload, map[string]any{"patch": patch}, nil
}

// AppendBoardCardUpdate compacts lists in the board lifecycle event. Legacy
// board events indexed both sides of changed lists and the current related
// refs even for scalar edits. Retain that ownership through the manifest.
func (s *Store) AppendBoardCardUpdate(ctx context.Context, actor string, event map[string]any) (map[string]any, error) {
	payload := workMap(event["payload"])
	legacy := cloneMap(payload)
	compact := false
	deltas := map[string]carddelta.List{}
	for _, field := range []string{"assignee_refs", "related_refs", "resolution_refs", "definition_of_done"} {
		value, ok := payload[field]
		if !ok {
			continue
		}
		delete(payload, field)
		compact = true
		previous, changed := payload["previous_"+field]
		if !changed {
			continue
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
	if !compact {
		legacy = nil
	}
	return s.appendEvent(ctx, actor, event, legacy)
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
		"list_deltas":   map[string]carddelta.List{"plan.steps": delta},
		"plan_activity": plans.SummarizeEventChange(old, next),
	}
	return insertWorkEventWithManifest(ctx, tx, actor, card, "card_updated", summary, payload, legacy)
}
