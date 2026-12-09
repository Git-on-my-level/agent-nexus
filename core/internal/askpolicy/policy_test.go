package askpolicy

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPolicyPresetAndValidation(t *testing.T) {
	now := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	p, err := Preset("solo-founder", now)
	if err != nil || p.Lint.Mode != Warn || p.Lint.EnforceAfter != "2026-12-23" || p.Rulings.AutoResolve != "off" {
		t.Fatalf("preset %+v: %v", p, err)
	}
	if p.Lint.Effective("possible_duplicate", p.Lint.Mode, now, "") != Warn ||
		p.Lint.Effective("possible_duplicate", p.Lint.Mode, now.AddDate(0, 0, 22), "") != Enforce ||
		p.Lint.Effective("missing_topic", p.Lint.Mode, now.AddDate(0, 0, 22), "") != Warn {
		t.Fatal("preset changes the wrong effective levels")
	}
	for _, raw := range []string{" ", "null", `{"lint":{"rules":{"invented":"warn"}}}`, `{"lint":{"enforce_after":"tomorrow"}}`, `{"ask":{"require":["by","by"]}}`,
		`{"ask":{"approval_topics":["Mixed Case"]}}`, `{"rulings":{"max_active_matchers":201}}`, `{"skips":{"mute_default":"14d"}}`} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestRelaxesMergePatch(t *testing.T) {
	before, _ := Preset("solo-founder", time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		key   string
		patch map[string]any
		want  bool
	}{
		{"raise cap", map[string]any{"ask": map[string]any{"max_words": 300}}, true},
		{"drop required", map[string]any{"ask": map[string]any{"require": []string{"topic"}}}, true},
		{"lower level", map[string]any{"lint": map[string]any{"rules": map[string]any{"possible_duplicate": "off"}}}, true},
		{"delay", map[string]any{"lint": map[string]any{"enforce_after": "2026-12-24"}}, true},
		{"auto answer", map[string]any{"rulings": map[string]any{"auto_resolve": "answer_reversible"}}, true},
		{"lower cap", map[string]any{"ask": map[string]any{"max_words": 200}}, false},
		{"tone", map[string]any{"ask": map[string]any{"tone": "terse"}}, false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			after, err := Merge(before, tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if got := Relaxes(before, after); got != tc.want {
				t.Fatalf("relaxes=%v", got)
			}
		})
	}
}

func TestRelaxesBatchingWaiversAndMatchers(t *testing.T) {
	before := Default()
	before.Lint.Mode = Warn
	before.Ask.Batching.GroupBy = []string{"title_key", "topic"}
	before.Lint.Waivable = map[string]bool{"possible_duplicate": false}
	before.Rulings.MaxActiveMatchers = 100
	for _, tc := range []struct {
		name  string
		patch string
		want  bool
	}{
		{"disable inherited checks", `{"ask":{"batching":{"level":"off"}}}`, true},
		{"raise inherited checks", `{"ask":{"batching":{"level":"enforce"}}}`, false},
		{"change grouping", `{"ask":{"batching":{"group_by":["title_key","subject"]}}}`, true},
		{"enable waiver", `{"lint":{"waivable":{"possible_duplicate":true}}}`, true},
		{"restore default waiver", `{"lint":{"waivable":{"possible_duplicate":null}}}`, true},
		{"lower matcher limit", `{"rulings":{"max_active_matchers":99}}`, false},
		{"raise matcher limit", `{"rulings":{"max_active_matchers":150}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var patch map[string]any
			if err := json.Unmarshal([]byte(tc.patch), &patch); err != nil {
				t.Fatal(err)
			}
			after, err := Merge(before, patch)
			if err != nil {
				t.Fatal(err)
			}
			if got := Relaxes(before, after); got != tc.want {
				t.Fatalf("relaxes=%v, want %v", got, tc.want)
			}
		})
	}
	before.Lint.Mode = Off
	after := before
	after.Ask.Batching.Level = Off
	if !Relaxes(before, after) {
		t.Fatal("turning off inherited batching must require a direct decision")
	}
}

func TestOpsAgentRoutingValidatesAndRelaxes(t *testing.T) {
	base := Default()
	if base.OpsAgent() != "" {
		t.Fatalf("default ops agent = %q", base.OpsAgent())
	}
	named := Default()
	named.Routing = &Routing{OpsAgent: "actor:ops"}
	if err := named.Validate(); err != nil {
		t.Fatal(err)
	}
	if !Relaxes(base, named) {
		t.Fatal("naming an ops agent must count as relaxing")
	}
	if Relaxes(named, named) || Relaxes(named, base) {
		t.Fatal("keeping or clearing the ops agent must not count as relaxing")
	}
	bad := Default()
	bad.Routing = &Routing{OpsAgent: "two words"}
	if bad.Validate() == nil {
		t.Fatal("expected an invalid ops agent id to fail validation")
	}
}

func TestQualityLevelAndProvenance(t *testing.T) {
	if Default().Lint.QualityBase() != Warn {
		t.Fatal("omitted lint.quality must warn")
	}
	for _, raw := range []string{`{"schema":1,"lint":{"quality":"strict"}}`, `{"schema":1,"ask":{"provenance":"always"}}`} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	r, err := Decode([]byte(`{"schema":1,"ask":{"provenance":"require","review_link":{"required_for":"approval"}},"lint":{"mode":"off","quality":"enforce"},"rulings":{"auto_resolve":"off","max_active_matchers":10}}`))
	if err != nil || r.Lint.QualityBase() != Enforce || r.Ask.Provenance != "require" {
		t.Fatalf("decode %+v: %v", r, err)
	}
	for _, tc := range []struct {
		key   string
		patch map[string]any
		want  bool
	}{
		{"quality to warn", map[string]any{"lint": map[string]any{"quality": "warn"}}, true},
		{"quality omitted", map[string]any{"lint": map[string]any{"quality": nil}}, true},
		{"quality rule to warn", map[string]any{"lint": map[string]any{"rules": map[string]any{"vague_plural": "warn"}}}, true},
		{"quality rule to off", map[string]any{"lint": map[string]any{"rules": map[string]any{"external_without_link": "off"}}}, true},
		{"quality rule to enforce", map[string]any{"lint": map[string]any{"rules": map[string]any{"vague_plural": "enforce"}}}, false},
		{"provenance off", map[string]any{"ask": map[string]any{"provenance": "off"}}, true},
		{"tone", map[string]any{"ask": map[string]any{"tone": "terse"}}, false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			after, err := Merge(r, tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if got := Relaxes(r, after); got != tc.want {
				t.Fatalf("relaxes=%v", got)
			}
		})
	}
	before := Default()
	after := before
	after.Lint.Quality = Enforce
	if Relaxes(before, after) {
		t.Fatal("raising quality is not a relaxation")
	}
	// Published policies leave lint.mode off. Omitted lint.quality still warns.
	published, err := Decode([]byte(`{"schema":1,"ask":{"review_link":{"required_for":"none"}},"lint":{"mode":"off"},"rulings":{"auto_resolve":"off","max_active_matchers":10}}`))
	if err != nil || published.Lint.Mode != Off || published.Lint.QualityBase() != Warn {
		t.Fatalf("published %+v: %v", published, err)
	}
	for _, tc := range []struct {
		key   string
		patch map[string]any
		want  bool
	}{
		{"drop omitted quality rule", map[string]any{"lint": map[string]any{"rules": map[string]any{"vague_plural": "off"}}}, true},
		{"restate warn", map[string]any{"lint": map[string]any{"rules": map[string]any{"vague_plural": "warn"}}}, false},
		{"ordinary rule already off", map[string]any{"lint": map[string]any{"rules": map[string]any{"missing_situation": "off"}}}, false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			after, err := Merge(published, tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if got := Relaxes(published, after); got != tc.want {
				t.Fatalf("relaxes=%v", got)
			}
		})
	}
}
