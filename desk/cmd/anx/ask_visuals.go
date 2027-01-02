package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// askAttachments collects the ask flags that may appear before or after the
// title. Other arguments, including a body that starts with a dash, pass
// through unchanged.
type askAttachments struct {
	dashboards []any
	visuals    []any
}

func (a *askAttachments) parse(args []string) ([]string, error) {
	rest := []string{}
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(rest, args[i+1:]...), nil
		}
		name, value, inline := strings.Cut(args[i], "=")
		if name != "--dashboard" && name != "--visuals" {
			rest = append(rest, args[i])
			continue
		}
		if !inline {
			i++
			if i == len(args) {
				return nil, fmt.Errorf("%s needs a value", name)
			}
			value = args[i]
		}
		if name == "--visuals" {
			panels, err := readPanels(value)
			if err != nil {
				return nil, err
			}
			a.visuals = append(a.visuals, panels...)
			continue
		}
		slug, label, _ := strings.Cut(value, ":")
		if slug == "" {
			return nil, errors.New("--dashboard needs SLUG or SLUG:LABEL")
		}
		link := object{"slug": slug}
		if label != "" {
			link["label"] = label
		}
		a.dashboards = append(a.dashboards, link)
	}
	return rest, nil
}

func readPanels(name string) ([]any, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 256<<10+1))
	if err != nil {
		return nil, err
	}
	var panels []json.RawMessage
	if len(data) > 256<<10 || json.Unmarshal(data, &panels) != nil || panels == nil {
		return nil, errors.New("--visuals needs a JSON array of panels up to 256 KiB")
	}
	out := make([]any, len(panels))
	for i, panel := range panels {
		out[i] = panel
	}
	return out, nil
}

// add appends to the lists a JSON ask already carries.
func (a askAttachments) add(payload map[string]any) error {
	for field, items := range map[string][]any{"dashboard_links": a.dashboards, "visuals": a.visuals} {
		if len(items) == 0 {
			continue
		}
		existing, ok := payload[field].([]any)
		if payload[field] != nil && !ok {
			return fmt.Errorf("%s must be an array", field)
		}
		payload[field] = append(existing, items...)
	}
	return nil
}
