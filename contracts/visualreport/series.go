package visualreport

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type CtxSource struct {
	Circle string `json:"circle"`
	View   string `json:"view"`
}

type SeriesSource struct {
	Ctx    *CtxSource        `json:"ctx,omitempty"`
	Series string            `json:"series,omitempty"`
	Labels map[string]string `json:"labels,omitempty"`
	Range  string            `json:"range,omitempty"`
	Agg    string            `json:"agg,omitempty"`
}
type SeriesFallback struct {
	AsOf string          `json:"as_of"`
	Data json.RawMessage `json:"data"`
}

var seriesName = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,79}$`)
var seriesRange = regexp.MustCompile(`^([1-9][0-9]{0,5})(s|m|h|d)$`)

func SeriesRange(raw string) (time.Duration, error) {
	m := seriesRange.FindStringSubmatch(raw)
	if m == nil {
		return 0, fmt.Errorf("range must be a positive integer duration in s, m, h or d, up to 3650d")
	}
	n, _ := strconv.Atoi(m[1])
	units := map[string]time.Duration{"s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}
	unit := units[m[2]]
	// Bound the integer before multiplication: overflowing time.Duration can
	// otherwise turn a huge positive range into a short or negative duration.
	if time.Duration(n) > (3650*24*time.Hour)/unit {
		return 0, fmt.Errorf("range exceeds 3650d")
	}
	return time.Duration(n) * unit, nil
}

var ctxTypes = []string{"metric", "metric-strip", "chart", "metric-chart", "table", "evidence-table"}
var snapshotTypes = append(ctxTypes, "callout", "explanation", "comparison")
var circleName = regexp.MustCompile(`^[a-z0-9][a-z0-9_/-]{0,126}$`)
var viewName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (v *validator) ctxBinding(panel map[string]any, path string) {
	if !contains(ctxTypes, fmt.Sprint(panel["type"])) {
		v.add(path+".source.ctx", "requires a data panel")
	}
	source, ok := object(panel["source"], path+".source", Shape{Required: []string{"ctx"}}, v.add)
	if !ok {
		return
	}
	ctx, ok := object(source["ctx"], path+".source.ctx", ctxShape, v.add)
	if !ok {
		return
	}
	circle, _ := ctx["circle"].(string)
	if !circleName.MatchString(circle) || strings.HasSuffix(circle, "/") {
		v.add(path+".source.ctx.circle", "must be a circle name")
	}
	view, _ := ctx["view"].(string)
	if !viewName.MatchString(view) {
		v.add(path+".source.ctx.view", "must be a view name")
	}
}

func (v *validator) seriesBinding(panel map[string]any, path string) {
	if !contains(seriesBindableTypes, fmt.Sprint(panel["type"])) {
		v.add(path+".source", "only charts, metrics, metric-strips and tables bind series")
	}
	source, ok := object(panel["source"], path+".source", seriesSourceShape, v.add)
	if ok {
		if name, ok := source["series"].(string); !ok || !seriesName.MatchString(name) {
			v.add(path+".source.series", "must be a series name")
		}
		if raw, exists := source["range"]; exists {
			s, ok := raw.(string)
			if _, err := SeriesRange(s); !ok || err != nil {
				v.add(path+".source.range", "must be a bounded duration")
			}
		}
		if panel["type"] == "live-timeline" {
			if _, exists := source["agg"]; exists {
				v.add(path+".source.agg", "live-timeline preserves observations and does not accept aggregation")
			}
			if raw, exists := source["range"].(string); exists {
				if d, err := SeriesRange(raw); err == nil && d > 90*24*time.Hour {
					v.add(path+".source.range", "live-timeline range must not exceed 90d")
				}
			}
		}
		if raw, exists := source["agg"]; exists {
			v.enum(raw, path+".source.agg", seriesSourceShape.values("agg")...)
		}
		if raw, exists := source["labels"]; exists {
			labels, ok := raw.(map[string]any)
			if !ok || len(labels) > 8 {
				v.add(path+".source.labels", "must have at most 8 labels")
			} else {
				for key, value := range labels {
					s, ok := value.(string)
					if !seriesName.MatchString(key) || !ok || len(s) > 128 {
						v.add(path+".source.labels", "contains an invalid label")
					}
				}
			}
		}
	}
}

func (v *validator) bindingData(panel map[string]any, path string, panelSources map[string]bool, reference func(any, string, map[string]bool)) {
	if data, ok := panel["data"].(map[string]any); panel["source"] != nil && (!ok || len(data) != 0) {
		v.add(path+".data", "bound panels use an empty data object; put snapshots in fallback")
	}
	if raw, exists := panel["fallback"]; exists {
		if panel["type"] == "live-timeline" {
			v.add(path+".fallback", "live-timeline does not accept a static fallback")
			return
		}
		f, ok := object(raw, path+".fallback", fallbackShape, v.add)
		if ok {
			v.timestamp(f["as_of"], path+".fallback.as_of", false)
			snapshot := map[string]any{}
			for k, value := range panel {
				snapshot[k] = value
			}
			delete(snapshot, "source")
			delete(snapshot, "fallback")
			snapshot["data"] = f["data"]
			v.panelData(snapshot, path+".fallback", panelSources, reference)
		}
	}
}
func (v *validator) metric(data any, path string) {
	m, ok := object(data, path, metricData, v.add)
	if !ok {
		return
	}
	if n, ok := numeric(m["value"]); ok {
		if math.Abs(n) > 1e12 {
			v.add(path+".value", "exceeds numeric bounds")
		}
	} else {
		v.text(m["value"], path+".value", 128, false)
	}
	if value, exists := m["unit"]; exists {
		v.text(value, path+".unit", 80, true)
	}
}
