package visualreport

import (
	"math"
	"strings"
)

func safeHTTPSURL(value any) bool {
	s, ok := value.(string)
	return ok && strings.HasPrefix(strings.ToLower(s), "https://") && safeURL(s)
}

func (v *validator) tableCell(raw any, path string) {
	const cellKindsMsg = "must be a string, a {meter, label?, tone?} object, a {pill, tone?} object, a {spark, label?, tone?} object, or a {link, label} object"
	if _, isStr := raw.(string); isStr {
		v.text(raw, path, 2000, true)
		return
	}
	m, ok := raw.(map[string]any)
	if !ok {
		v.add(path, cellKindsMsg)
		return
	}
	_, hasMeter := m["meter"]
	_, hasPill := m["pill"]
	_, hasSpark := m["spark"]
	_, hasLink := m["link"]
	kinds := 0
	if hasMeter {
		kinds++
	}
	if hasPill {
		kinds++
	}
	if hasSpark {
		kinds++
	}
	if hasLink {
		kinds++
	}
	if kinds != 1 {
		v.add(path, cellKindsMsg)
		return
	}
	switch {
	case hasMeter:
		cell, ok := object(m, path, tableCellMeter, v.add)
		if !ok {
			return
		}
		if n, good := numeric(cell["meter"]); !good || n < 0 || n > 1 {
			v.add(path+".meter", "must be a finite number between 0 and 1")
		}
		if x, exists := cell["label"]; exists {
			v.text(x, path+".label", 80, true)
		}
		if x, exists := cell["tone"]; exists {
			v.enum(x, path+".tone", tableCellMeter.values("tone")...)
		}
	case hasPill:
		cell, ok := object(m, path, tableCellPill, v.add)
		if !ok {
			return
		}
		v.text(cell["pill"], path+".pill", 80, false)
		if x, exists := cell["tone"]; exists {
			v.enum(x, path+".tone", tableCellPill.values("tone")...)
		}
	case hasSpark:
		cell, ok := object(m, path, tableCellSpark, v.add)
		if !ok {
			return
		}
		vals := v.arr(cell["spark"], path+".spark", 30, 2)
		for _, value := range vals {
			n, good := numeric(value)
			if !good || math.Abs(n) > 1e12 {
				v.add(path+".spark", "must contain finite numbers within ±1e12")
				break
			}
		}
		if x, exists := cell["label"]; exists {
			v.text(x, path+".label", 40, true)
		}
		if x, exists := cell["tone"]; exists {
			v.enum(x, path+".tone", tableCellSpark.values("tone")...)
		}
	case hasLink:
		cell, ok := object(m, path, tableCellLink, v.add)
		if !ok {
			return
		}
		if !safeCellLink(cell["link"]) {
			v.add(path+".link", "must be an absolute HTTPS URL without credentials and with an ASCII hostname, or a same-origin ANX inbox or dashboard path")
		}
		v.text(cell["label"], path+".label", 80, false)
	}
}
