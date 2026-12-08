// Package askpolicy validates the workspace's deterministic ask policy.
package askpolicy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Level string

const (
	Off     Level = "off"
	Warn    Level = "warn"
	Enforce Level = "enforce"
)

var Slug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

var Codes = []string{
	"missing_topic", "missing_by", "by_too_far", "missing_default", "missing_recommendation",
	"review_link_required", "title_too_long", "too_long", "pointer_only", "named_pr_without_link",
	"too_many_alternatives", "possible_duplicate", "duplicate_other_requester",
	"recently_skipped", "already_ruled", "batchable",
	"external_without_link", "circular_recommendation", "vague_plural", "unchecked_sources",
}

// QualityCodes are the deterministic 30-second-stranger checks. An empty
// lint.quality means enforce. Per-rule overrides and ANX_ASK_LINT still cap them.
var QualityCodes = []string{
	"external_without_link", "circular_recommendation", "vague_plural", "unchecked_sources",
}

type Rules struct {
	Schema   int      `json:"schema"`
	Ask      Ask      `json:"ask"`
	Lint     Lint     `json:"lint"`
	Rulings  Rulings  `json:"rulings"`
	Learning Learning `json:"learning"`
	Routing  Routing  `json:"routing,omitempty"`
}

type Ask struct {
	Require         []string   `json:"require,omitempty"`
	ApprovalTopics  []string   `json:"approval_topics,omitempty"`
	ReviewLink      ReviewLink `json:"review_link"`
	MaxTitleChars   int        `json:"max_title_chars,omitempty"`
	MaxWords        int        `json:"max_words,omitempty"`
	MaxAlternatives int        `json:"max_alternatives,omitempty"`
	DefaultAfter    string     `json:"default_after,omitempty"`
	MaxBy           string     `json:"max_by,omitempty"`
	Tone            string     `json:"tone,omitempty"`
	Batching        Batching   `json:"batching"`
	// Provenance is off or require. require bounces asks that cite a
	// subject or review link without checked_sources or missing_context.
	Provenance string `json:"provenance,omitempty"`
}

type ReviewLink struct {
	RequiredFor string   `json:"required_for"`
	AcceptKinds []string `json:"accept_kinds,omitempty"`
}

type Batching struct {
	MinGroup int      `json:"min_group,omitempty"`
	GroupBy  []string `json:"group_by,omitempty"`
	Level    Level    `json:"level,omitempty"`
}

type Lint struct {
	Mode Level `json:"mode"`
	// Quality governs the stranger-test rules. Empty means enforce so a
	// workspace that never set it still rejects context-free asks. Set warn
	// or off to restore the previous non-blocking behavior for those rules.
	Quality          Level            `json:"quality,omitempty"`
	EnforceAfter     string           `json:"enforce_after,omitempty"`
	Rules            map[string]Level `json:"rules,omitempty"`
	Waivable         map[string]bool  `json:"waivable,omitempty"`
	ExemptRequesters []string         `json:"exempt_requesters,omitempty"`
	// Hook is an optional external checker. Empty URL and mode stay off.
	// The product does not call a model; the workspace supplies the hook.
	Hook Hook `json:"hook,omitempty"`
}

// Hook is the optional external semantic lint. Mode off or an empty URL skips it.
type Hook struct {
	URL       string `json:"url,omitempty"`
	Mode      Level  `json:"mode,omitempty"`
	TimeoutMS int    `json:"timeout_ms,omitempty"`
}

// Routing names the agent that receives mechanical ops asks before a human does.
type Routing struct {
	OpsAgent string `json:"ops_agent,omitempty"`
}

type Rulings struct {
	AutoResolve       string  `json:"auto_resolve"`
	MaxHistoryShare   float64 `json:"max_history_share"`
	MinAgreement      float64 `json:"min_agreement"`
	MaxActiveMatchers int     `json:"max_active_matchers"`
}

type Learning struct {
	AgentsMayPropose bool `json:"agents_may_propose"`
}

func Default() Rules {
	return Rules{Schema: 1, Ask: Ask{ReviewLink: ReviewLink{RequiredFor: "approval"}},
		Lint: Lint{Mode: Off}, Rulings: Rulings{AutoResolve: "off", MaxHistoryShare: .25, MinAgreement: .8, MaxActiveMatchers: 200},
		Learning: Learning{AgentsMayPropose: true}}
}

func Preset(name string, now time.Time) (Rules, error) {
	r := Default()
	switch name {
	case "minimal":
		r.Lint.Mode = Warn
	case "solo-founder", "team":
		r.Ask = Ask{
			Require:        []string{"topic", "by", "default", "recommendation"},
			ApprovalTopics: []string{"workflow-edit", "ui-approval", "config-merge", "access-grant"},
			ReviewLink:     r.Ask.ReviewLink, MaxTitleChars: 100, MaxWords: 250, MaxAlternatives: 3,
			DefaultAfter: "48h", MaxBy: "14d", Tone: "plain",
			Batching: Batching{MinGroup: 3, GroupBy: []string{"by", "topic"}, Level: Warn},
		}
		r.Lint.Mode = Warn
		if name == "solo-founder" {
			r.Lint.EnforceAfter = now.UTC().AddDate(0, 0, 22).Format(time.DateOnly)
			r.Lint.Rules = map[string]Level{"review_link_required": Enforce, "possible_duplicate": Enforce}
		}
	default:
		return Rules{}, fmt.Errorf("unknown policy preset %q", name)
	}
	return r, nil
}

// Decode applies defaults for omitted optional fields and disallows unknown rules.
func Decode(raw []byte) (Rules, error) {
	r := Default()
	if len(raw) > 16*1024 || len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' {
		return r, errors.New("rules must be a JSON object of at most 16 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&r); err != nil {
		return r, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return r, errors.New("rules must contain one JSON object")
	}
	return r, r.Validate()
}

func (r Rules) Validate() error {
	a, l, m := r.Ask, r.Lint, r.Rulings
	if r.Schema != 1 || !validLevel(l.Mode) || (l.Quality != "" && !validLevel(l.Quality)) ||
		!oneOf(a.ReviewLink.RequiredFor, "none", "approval", "all") ||
		!oneOf(a.Provenance, "", "off", "require") ||
		!oneOf(a.Tone, "", "plain", "terse", "detailed") || !oneOf(m.AutoResolve, "off", "tell", "answer_reversible") {
		return errors.New("invalid policy schema, lint mode, review-link requirement, tone or ruling effect")
	}
	if err := l.Hook.validate(); err != nil {
		return err
	}
	if r.Routing.OpsAgent != "" && (len(r.Routing.OpsAgent) > 96 || strings.ContainsAny(r.Routing.OpsAgent, " \r\n\t")) {
		return errors.New("routing.ops_agent must be an actor id")
	}
	if a.MaxTitleChars < 0 || a.MaxTitleChars > 160 || a.MaxWords < 0 || a.MaxWords > 10000 ||
		a.MaxAlternatives < 0 || a.MaxAlternatives > 5 || a.Batching.MinGroup < 0 || a.Batching.MinGroup > 64 ||
		m.MaxActiveMatchers < 1 || m.MaxActiveMatchers > 200 || m.MaxHistoryShare < 0 || m.MaxHistoryShare > 1 ||
		m.MinAgreement < 0 || m.MinAgreement > 1 {
		return errors.New("policy limits are out of range")
	}
	if a.Batching.Level != "" && !validLevel(a.Batching.Level) {
		return errors.New("invalid batching level")
	}
	if l.EnforceAfter != "" {
		if _, err := time.Parse(time.DateOnly, l.EnforceAfter); err != nil {
			return errors.New("enforce_after must be a date in YYYY-MM-DD form")
		}
	}
	for _, duration := range []string{a.DefaultAfter, a.MaxBy} {
		if duration != "" && Duration(duration) == 0 {
			return errors.New("default_after and max_by must be positive durations up to 365 days")
		}
	}
	if len(a.ApprovalTopics) > 24 || len(l.ExemptRequesters) > 24 {
		return errors.New("approval_topics and exempt_requesters support up to 24 entries each")
	}
	for _, topic := range a.ApprovalTopics {
		if !Slug.MatchString(topic) {
			return errors.New("approval topics must be slugs")
		}
	}
	for _, who := range l.ExemptRequesters {
		if who == "" || len(who) > 96 || strings.ContainsAny(who, " \r\n\t") {
			return errors.New("exempt requesters must be actor handles or IDs")
		}
	}
	if !validList(a.Require, "topic", "by", "default", "recommendation") ||
		!validList(a.ReviewLink.AcceptKinds, "pr", "preview", "screenshot", "card", "doc", "link") ||
		!validList(a.Batching.GroupBy, "by", "topic", "title_key", "subject") {
		return errors.New("invalid or repeated required field, review-link kind or batching field")
	}
	for code, level := range l.Rules {
		if !slices.Contains(Codes, code) || !validLevel(level) {
			return fmt.Errorf("invalid lint rule or level for %q", code)
		}
	}
	for code := range l.Waivable {
		if !slices.Contains(Codes, code) {
			return fmt.Errorf("unknown waiver code %q", code)
		}
	}
	return nil
}

func oneOf(s string, values ...string) bool { return slices.Contains(values, s) }

func validList(list []string, values ...string) bool {
	for i, v := range list {
		if !oneOf(v, values...) || slices.Contains(list[:i], v) {
			return false
		}
	}
	return true
}

func validLevel(v Level) bool { return v == Off || v == Warn || v == Enforce }

func Rank(v Level) int {
	switch v {
	case Warn:
		return 1
	case Enforce:
		return 2
	default:
		return 0
	}
}

// QualityBase is enforce when the workspace has not set lint.quality.
func (l Lint) QualityBase() Level {
	if l.Quality == "" {
		return Enforce
	}
	return l.Quality
}

func (h Hook) validate() error {
	if h.Mode != "" && !validLevel(h.Mode) {
		return errors.New("lint.hook.mode must be off, warn or enforce")
	}
	if h.TimeoutMS != 0 && (h.TimeoutMS < 100 || h.TimeoutMS > 3000) {
		return errors.New("lint.hook.timeout_ms must be from 100 to 3000")
	}
	if h.URL == "" {
		return nil
	}
	if len(h.URL) > 200 || !strings.HasPrefix(h.URL, "https://") || strings.ContainsAny(h.URL, " \r\n\t") {
		return errors.New("lint.hook.url must be an https URL of at most 200 characters")
	}
	return nil
}

func (l Lint) Effective(code string, base Level, now time.Time, cap Level) Level {
	if validLevel(l.Rules[code]) {
		base = l.Rules[code]
	}
	if base == Enforce && l.EnforceAfter != "" && now.UTC().Format(time.DateOnly) < l.EnforceAfter {
		base = Warn
	}
	if validLevel(cap) && Rank(cap) < Rank(base) {
		return cap
	}
	return base
}

func Duration(raw string) time.Duration {
	if days, found := strings.CutSuffix(raw, "d"); found {
		n, err := strconv.Atoi(days)
		if err == nil && n > 0 && n <= 365 {
			return time.Duration(n) * 24 * time.Hour
		}
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 || d > 365*24*time.Hour {
		return 0
	}
	return d
}

func ValidateNotes(notes string) error {
	if utf8.RuneCountInString(notes) > 8000 || strings.ContainsRune(notes, 0) {
		return errors.New("notes_md must have at most 8000 characters")
	}
	return nil
}

func Digest(rules []byte, notes string) string {
	hash := sha256.New()
	hash.Write(rules)
	hash.Write([]byte(notes))
	return hex.EncodeToString(hash.Sum(nil)[:8])
}

func Merge(base Rules, patch map[string]any) (Rules, error) {
	raw, _ := json.Marshal(base)
	var current map[string]any
	if err := json.Unmarshal(raw, &current); err != nil {
		return Rules{}, err
	}
	mergeObject(current, patch)
	raw, err := json.Marshal(current)
	if err != nil {
		return Rules{}, err
	}
	return Decode(raw)
}

func mergeObject(dst, patch map[string]any) {
	for key, value := range patch {
		switch value := value.(type) {
		case nil:
			delete(dst, key)
		case map[string]any:
			nested, ok := dst[key].(map[string]any)
			if !ok {
				nested = make(map[string]any)
			}
			mergeObject(nested, value)
			dst[key] = nested
		default:
			dst[key] = value
		}
	}
}
