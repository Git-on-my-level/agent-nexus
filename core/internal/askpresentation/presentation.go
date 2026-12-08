// Package askpresentation carries additive, authored decision copy. It performs
// no rewriting and no reads; legacy event bodies remain valid.
package askpresentation

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"agent-nexus-reviewlinks"
)

var keys = []string{"situation", "impact", "recommendation", "alternatives", "if_no_answer", "details", "evidence", "review_links", "stakes", "presentation_revision", "presentation_rewrite", "items", "checked_sources", "missing_context", "category", "escalation"}

// Copy projects only presentation fields from an already-authorized event.
func Copy(dst, src map[string]any) {
	for _, key := range keys {
		if v, ok := src[key]; ok && v != nil {
			dst[key] = v
		}
	}
}

// Validate checks optional new fields while accepting legacy payloads and
// preserving unknown fields for forward compatibility.
func Validate(payload map[string]any) error {
	if err := ValidateReviewLinks(payload); err != nil {
		return err
	}
	for _, key := range []string{"situation", "impact", "if_no_answer", "details"} {
		if v, ok := payload[key]; ok {
			max := 4000
			if key == "details" {
				max = 32000
			}
			if err := text(v, key, max, false); err != nil {
				return err
			}
		}
	}
	if v, ok := payload["recommendation"]; ok {
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("recommendation must be an object with action and why")
		}
		if err := text(obj["action"], "recommendation.action", 240, true); err != nil {
			return err
		}
		if err := text(obj["why"], "recommendation.why", 4000, true); err != nil {
			return err
		}
	}
	if v, ok := payload["alternatives"]; ok {
		list, ok := v.([]any)
		if !ok || len(list) > 5 {
			return fmt.Errorf("alternatives must be an array of at most 5 entries")
		}
		for i, v := range list {
			obj, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("alternatives[%d] must be an object", i)
			}
			if err := text(obj["action"], fmt.Sprintf("alternatives[%d].action", i), 240, true); err != nil {
				return err
			}
			if err := text(obj["consequence"], fmt.Sprintf("alternatives[%d].consequence", i), 4000, true); err != nil {
				return err
			}
		}
	}
	if v, ok := payload["stakes"]; ok && v != nil {
		// Stakes let a reader size a decision before opening it: whether it can
		// be undone and what it costs. Both are the asker's claim, shown as such.
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("stakes must be an object with irreversible and cost")
		}
		for key, value := range obj {
			switch key {
			case "irreversible":
				if _, ok := value.(bool); !ok {
					return fmt.Errorf("stakes.irreversible must be a boolean")
				}
			case "cost":
				if err := text(value, "stakes.cost", 80, true); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unknown stakes field %s", key)
			}
		}
	}
	if err := validateItems(payload["items"]); err != nil {
		return err
	}
	if err := validateSources(payload["checked_sources"]); err != nil {
		return err
	}
	if v, ok := payload["missing_context"]; ok {
		if err := text(v, "missing_context", 500, false); err != nil {
			return err
		}
	}
	if v, ok := payload["category"]; ok {
		s, _ := v.(string)
		if s != "human_decision" && s != "ops_hygiene" {
			return fmt.Errorf("category must be human_decision or ops_hygiene")
		}
	}
	if v, ok := payload["escalation"]; ok && v != nil {
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("escalation must be an object with reason and attempted")
		}
		if err := text(obj["reason"], "escalation.reason", 500, true); err != nil {
			return err
		}
		if err := text(obj["attempted"], "escalation.attempted", 500, true); err != nil {
			return err
		}
	}
	return nil
}

func validateItems(raw any) error {
	if raw == nil {
		return nil
	}
	list, ok := raw.([]any)
	if !ok || len(list) > 12 {
		return fmt.Errorf("items must be an array of at most 12 entries")
	}
	seen := map[string]bool{}
	for i, v := range list {
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("items[%d] must be an object", i)
		}
		id, _ := obj["id"].(string)
		if !itemID.MatchString(id) || seen[id] {
			return fmt.Errorf("items[%d].id must be a unique slug", i)
		}
		seen[id] = true
		if err := text(obj["label"], fmt.Sprintf("items[%d].label", i), 200, true); err != nil {
			return err
		}
		for _, key := range []string{"summary", "impact"} {
			if _, present := obj[key]; present {
				if err := text(obj[key], fmt.Sprintf("items[%d].%s", i, key), 500, false); err != nil {
					return err
				}
			}
		}
		if rec, present := obj["recommendation"]; present && rec != nil {
			s, _ := rec.(string)
			if s != "approve" && s != "hold" && s != "reject" {
				return fmt.Errorf("items[%d].recommendation must be approve, hold or reject", i)
			}
		}
	}
	return nil
}

var itemID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func validateSources(raw any) error {
	if raw == nil {
		return nil
	}
	list, ok := raw.([]any)
	if !ok || len(list) > 16 {
		return fmt.Errorf("checked_sources must be an array of at most 16 entries")
	}
	for i, v := range list {
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("checked_sources[%d] must be an object", i)
		}
		if err := text(obj["ref"], fmt.Sprintf("checked_sources[%d].ref", i), 200, true); err != nil {
			return err
		}
		if _, present := obj["note"]; present {
			if err := text(obj["note"], fmt.Sprintf("checked_sources[%d].note", i), 200, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateReviewLinks checks the two authoring fields without inspecting prose.
func ValidateReviewLinks(payload map[string]any) error {
	if raw, present := payload["review_links"]; present {
		if err := reviewlinks.ValidateLinks(raw); err != nil {
			return err
		}
	}
	if raw, present := payload["review_links_waived"]; present {
		reason, _ := raw.(string)
		if !reviewlinks.ValidWaiver(reason) {
			return fmt.Errorf("review_links_waived must be a reason of at least 10 characters")
		}
	}
	return nil
}

// ProjectReviewLinks adds a response field to an authorized ask or batch
// context using only its already-hydrated structured data.
func ProjectReviewLinks(item map[string]any) {
	item["review_links"] = reviewlinks.Objects(reviewlinks.Effective(item))
}

// Project copies and maps the presentation fields for a brief decision.
func Project(dst, src map[string]any) {
	Copy(dst, src)
	if refs, ok := src["related_refs"]; ok && refs != nil {
		dst["related_refs"] = refs
	}
	ProjectReviewLinks(dst)
}

func text(v any, name string, max int, required bool) error {
	s, ok := v.(string)
	if !ok || (required && strings.TrimSpace(s) == "") || utf8.RuneCountInString(s) > max {
		qualifier := ""
		if required {
			qualifier = " with non-empty text"
		}
		return fmt.Errorf("%s must be a string%s of at most %d characters", name, qualifier, max)
	}
	return nil
}
