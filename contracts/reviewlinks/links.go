// Package reviewlinks implements the shared core and CLI rules for ask links.
package reviewlinks

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxAuthored     = 8
	MaxLabel        = 120
	RequiredCode    = "review_link_required"
	RequiredMessage = "This ask needs a review link. Add review_links: [{label,url,kind}] or use --review-link label=url. To waive, set review_links_waived to a reason of at least 10 characters or use --no-review-link --reason."
)

type Link struct {
	Label string `json:"label" yaml:"label"`
	URL   string `json:"url" yaml:"url"`
	Kind  string `json:"kind,omitempty" yaml:"kind,omitempty"`
}

var (
	githubPR    = regexp.MustCompile(`(?i)^/([a-z0-9_.-]+)/([a-z0-9_.-]+)/pull/([0-9]+)(/|$)`)
	githubIssue = regexp.MustCompile(`(?i)^/[^/]+/[^/]+/issues/[0-9]+(/|$)`)
	previewHost = regexp.MustCompile(`(?i)(testflight|preview|vercel|netlify)`)
	docHost     = regexp.MustCompile(`(?i)(^|[.-])(docs?|markdown|gist|notion|drive)([.-]|$)`)
	docPath     = regexp.MustCompile(`(?i)(^|/)(docs?|markdown)(/|$)`)
)

func ValidKind(kind string) bool {
	return slices.Contains([]string{"pr", "preview", "screenshot", "card", "doc", "link"}, kind)
}

func parse(raw string) (*url.URL, bool) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "\\") || strings.ContainsFunc(raw, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r)
	}) {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || strings.Contains(u.Path, "\\") {
		return nil, false
	}
	if strings.HasPrefix(raw, "/o/") {
		return u, strings.HasPrefix(path.Clean(u.Path)+"/", "/o/") && u.Host == ""
	}
	return u, (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}

func ValidURL(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// normalizedURL folds scheme and host case, default ports and trailing slashes.
// Query strings and fragments can point to distinct review targets.
func normalizedURL(u url.URL) string {
	u.Host = strings.ToLower(u.Host)
	if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		u.Host = strings.TrimSuffix(u.Host, ":"+u.Port())
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u.String()
}

func infer(u *url.URL, label string) string {
	host := strings.ToLower(u.Hostname())
	if host == "github.com" || host == "www.github.com" {
		if githubPR.MatchString(u.Path) {
			return "pr"
		}
		if githubIssue.MatchString(u.Path) {
			return "link"
		}
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".svg", ".bmp", ".ico":
		return "screenshot"
	}
	if previewHost.MatchString(host) || strings.Contains(strings.ToLower(label), "preview") {
		return "preview"
	}
	if strings.Contains(u.Path, "/initiatives/") || strings.HasPrefix(strings.ToLower(label), "card:") {
		return "card"
	}
	if docHost.MatchString(host) || docPath.MatchString(u.Path) {
		return "doc"
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".md", ".markdown", ".pdf", ".doc", ".docx":
		return "doc"
	}
	return "link"
}

func objectEntries(raw any) ([]map[string]any, bool) {
	switch list := raw.(type) {
	case []map[string]any:
		return list, true
	case []any:
		out := make([]map[string]any, len(list))
		for i, v := range list {
			out[i], _ = v.(map[string]any)
		}
		return out, true
	default:
		return nil, false
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func ValidateLinks(raw any) error {
	list, ok := objectEntries(raw)
	if !ok || len(list) > MaxAuthored {
		return fmt.Errorf("review_links must be an array of at most %d entries", MaxAuthored)
	}
	for i, entry := range list {
		if entry == nil {
			return fmt.Errorf("review_links[%d] must be an object with label, url and optional kind", i)
		}
		for key := range entry {
			if key != "label" && key != "url" && key != "kind" {
				return fmt.Errorf("unknown review_links[%d] field %q", i, key)
			}
		}
		label := str(entry["label"])
		if strings.TrimSpace(label) == "" || utf8.RuneCountInString(label) > MaxLabel {
			return fmt.Errorf("review_links[%d].label must contain 1 to %d characters", i, MaxLabel)
		}
		if !ValidURL(str(entry["url"])) {
			return fmt.Errorf("review_links[%d].url must be an HTTP(S) URL without credentials or a same-origin /o/ path", i)
		}
		if kind, present := entry["kind"]; present && !ValidKind(str(kind)) {
			return fmt.Errorf("review_links[%d].kind must be pr, preview, screenshot, card, doc or link", i)
		}
	}
	return nil
}

func ValidWaiver(reason string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(reason)) >= 10
}

func Objects(links []Link) []map[string]any {
	out := make([]map[string]any, 0, len(links))
	for _, link := range links {
		entry := map[string]any{"label": link.Label, "url": link.URL}
		if link.Kind != "" {
			entry["kind"] = link.Kind
		}
		out = append(out, entry)
	}
	return out
}

type linkSet struct {
	links []Link
	seen  map[string]bool
}

func (s *linkSet) add(label, raw, kind string) {
	u, ok := parse(raw)
	if !ok {
		return
	}
	key := normalizedURL(*u)
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	label = strings.TrimSpace(label)
	if label == "" {
		label = strings.TrimSpace(raw)
	}
	if !ValidKind(kind) {
		kind = infer(u, label)
	}
	// Historical evidence is allowed longer labels than authored review links.
	if utf8.RuneCountInString(label) > MaxLabel {
		label = string([]rune(label)[:MaxLabel-1]) + "…"
	}
	s.links = append(s.links, Link{label, strings.TrimSpace(raw), kind})
}

// Effective maps already-hydrated structured fields. It is safe to call on
// read paths because it never consults the ask's text or other records.
func Effective(payload map[string]any) []Link {
	set := structured(payload)
	return set.links
}

func structured(payload map[string]any) linkSet {
	set := linkSet{links: []Link{}, seen: map[string]bool{}}
	for _, field := range []string{"review_links", "evidence"} {
		entries, _ := objectEntries(payload[field])
		for _, entry := range entries {
			kind := ""
			if field == "review_links" {
				kind = str(entry["kind"])
			}
			set.add(str(entry["label"]), str(entry["url"]), kind)
		}
	}
	return set
}
