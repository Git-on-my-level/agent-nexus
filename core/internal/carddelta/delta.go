package carddelta

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// List preserves order and duplicate elements. Removed indexes identify entries
// without repeating their content in an event that originally carried only the
// new list. An edited entry is a removal and an addition.
type List struct {
	Added   []Addition `json:"added,omitempty"`
	Removed []int      `json:"removed,omitempty"`
	Order   []int      `json:"order,omitempty"`
	Count   int        `json:"count"`
	SHA256  string     `json:"sha256"`
	Null    bool       `json:"null,omitempty"`
}

type Addition struct {
	Index int             `json:"index"`
	Value json.RawMessage `json:"value"`
}

func array(value any) ([]json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	// Stored events decode object additions back into maps. Normalize object
	// key order so a typed plan step and its JSON representation replay alike.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var values []any
	if err := decoder.Decode(&values); err != nil || values == nil {
		return nil, err
	}
	items := make([]json.RawMessage, len(values))
	for i, value := range values {
		items[i], err = json.Marshal(value)
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func digest(items []json.RawMessage) string {
	raw, _ := json.Marshal(items)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func Between(before, after any) (List, error) {
	base, err := array(before)
	if err != nil {
		return List{}, err
	}
	result, err := array(after)
	if err != nil {
		return List{}, err
	}
	delta := List{Count: len(result), SHA256: digest(result), Null: result == nil}
	positions := make(map[string][]int, len(base))
	for i, value := range base {
		key := string(value)
		positions[key] = append(positions[key], i)
	}
	kept := make([]bool, len(base))
	order := make([]int, 0, len(result))
	for i, value := range result {
		key := string(value)
		matches := positions[key]
		if len(matches) == 0 {
			delta.Added = append(delta.Added, Addition{Index: i, Value: value})
			continue
		}
		index := matches[0]
		positions[key] = matches[1:]
		kept[index] = true
		order = append(order, index)
	}
	for i, keep := range kept {
		if !keep {
			delta.Removed = append(delta.Removed, i)
		}
	}
	if !slices.IsSorted(order) {
		delta.Order = order
	}
	return delta, nil
}

// Apply verifies the result before returning it to the caller.
func (d List) Apply(before any) ([]json.RawMessage, error) {
	base, err := array(before)
	if err != nil {
		return nil, err
	}
	invalid := fmt.Errorf("invalid card update list delta")
	removed := make([]bool, len(base))
	for _, i := range d.Removed {
		if i < 0 || i >= len(base) || removed[i] {
			return nil, invalid
		}
		removed[i] = true
	}
	order := d.Order
	if order == nil {
		for i, deleted := range removed {
			if !deleted {
				order = append(order, i)
			}
		}
	}
	if d.Count != len(base)-len(d.Removed)+len(d.Added) || d.Count != len(order)+len(d.Added) || d.Null && d.Count != 0 {
		return nil, invalid
	}
	var result []json.RawMessage
	if !d.Null {
		result = make([]json.RawMessage, d.Count)
	}
	for _, item := range d.Added {
		if item.Index < 0 || item.Index >= len(result) || result[item.Index] != nil || !json.Valid(item.Value) {
			return nil, invalid
		}
		result[item.Index] = item.Value
	}
	for i := range result {
		if result[i] == nil {
			index := order[0]
			if index < 0 || index >= len(base) || removed[index] {
				return nil, invalid
			}
			result[i] = base[index]
			removed[index] = true
			order = order[1:]
		}
	}
	if digest(result) != d.SHA256 {
		return nil, fmt.Errorf("card update list checksum mismatch")
	}
	return result, nil
}

// ApplyPatch replays work annotations or list changes atop the prior state.
// The caller supplies the state immediately before the event. Canonical
// creation and non-patch mutations retain their own replay semantics.
func ApplyPatch(previous, patch map[string]any, lists map[string]List) (map[string]any, error) {
	out := make(map[string]any, len(previous)+len(patch)+len(lists))
	for key, value := range previous {
		out[key] = value
	}
	for key, value := range patch {
		out[key] = value
	}
	for key, delta := range lists {
		// The caller supplies the annotation predecessor for work events and
		// the dedicated card-plan predecessor for plan events.
		key = strings.TrimPrefix(key, "work_metadata.")
		parent, field, nested := strings.Cut(key, ".")
		base := previous[key]
		if nested {
			object, _ := previous[parent].(map[string]any)
			base = object[field]
		}
		list, err := delta.Apply(base)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if nested {
			object, _ := out[parent].(map[string]any)
			copy := make(map[string]any, len(object)+1)
			for field, value := range object {
				copy[field] = value
			}
			copy[field] = list
			out[parent] = copy
		} else {
			out[key] = list
		}
	}
	return out, nil
}
