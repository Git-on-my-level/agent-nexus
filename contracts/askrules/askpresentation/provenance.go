package askpresentation

import "fmt"

// validateProvenance checks the optional fields that say what the filing
// agent read (checked_sources), what it could not see (missing_context) and
// whether the ask needs a human (category).
func validateProvenance(payload map[string]any) error {
	if raw, ok := payload["checked_sources"]; ok {
		list, ok := raw.([]any)
		if !ok || len(list) > 16 {
			return fmt.Errorf("checked_sources must be an array of at most 16 entries")
		}
		for i, v := range list {
			obj, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("checked_sources[%d] must be an object with ref", i)
			}
			if err := text(obj["ref"], fmt.Sprintf("checked_sources[%d].ref", i), 200, true); err != nil {
				return err
			}
			if note, present := obj["note"]; present {
				if err := text(note, fmt.Sprintf("checked_sources[%d].note", i), 200, false); err != nil {
					return err
				}
			}
		}
	}
	if v, ok := payload["missing_context"]; ok {
		if err := text(v, "missing_context", 500, false); err != nil {
			return err
		}
	}
	if v, ok := payload["category"]; ok {
		if s, _ := v.(string); s != "human_decision" && s != "ops_hygiene" {
			return fmt.Errorf("category must be human_decision or ops_hygiene")
		}
	}
	return nil
}
