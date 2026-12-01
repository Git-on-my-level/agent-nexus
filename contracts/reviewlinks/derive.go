package reviewlinks

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	tokenPattern = regexp.MustCompile(`(?i)https?://[^\s<>"\x60]+|\b[a-z0-9_.-]+/[a-z0-9_.-]+#[0-9]+\b`)
	repoRef      = regexp.MustCompile(`(?i)^([a-z0-9_.-]+)/([a-z0-9_.-]+)#([0-9]+)$`)
	barePR       = regexp.MustCompile(`(?i)\b(?:pull requests?(?:\s*#\s*|\s+)|prs?\s*#\s*)([0-9]+)\b`)
	approval     = regexp.MustCompile(`(?i)\b(?:approve|review|merge|ship|sign[ -]off|re[ -]?check|look at|check|accept)\b`)
	reviewable   = regexp.MustCompile(`(?i)\b(?:pull requests?|pr\s*#\s*[0-9]+|[a-z0-9_.-]+/[a-z0-9_.-]+#[0-9]+|previews?|testflight|builds?|screens?|ui|designs?|mockups?|screenshots?|prototypes?|docs?|documents?|specs?|runbooks?)\b`)
)

func hasReviewPhrase(text string) bool {
	for _, clause := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ';' || r == '?' || r == '!' }) {
		// Require a distinct thing after an approval verb. In particular,
		// “review the record” and “build support” have no review target.
		if verb := approval.FindStringIndex(clause); verb != nil && reviewable.MatchString(clause[verb[1]:]) {
			return true
		}
	}
	return false
}

// NeedsReview classifies the question and recommended action. Callers account
// for the authenticated requester, waiver and inherited batch context.
func NeedsReview(payload map[string]any) bool {
	kind := strings.TrimSpace(str(payload["kind"]))
	return (kind == "" || kind == "ask") &&
		(hasReviewPhrase(str(payload["title"])) || hasReviewPhrase(str(object(payload["recommendation"])["action"])))
}

type CardURL func(ref string) string

// Derive runs on one authored ask. The optional callback translates a card ref
// only where the caller knows the browser workspace path.
func Derive(payload map[string]any, cardURL CardURL) []Link {
	set := structured(payload)
	if len(set.links) >= MaxAuthored {
		return set.links[:MaxAuthored]
	}
	recommendation := object(payload["recommendation"])
	fields := []string{
		str(payload["title"]), str(payload["situation"]), str(payload["impact"]),
		str(recommendation["action"]), str(recommendation["why"]), str(payload["details"]), str(payload["body"]),
	}
	repos := map[string]string{}
	addRepo := func(owner, repo string) {
		if owner != "." && owner != ".." && repo != "." && repo != ".." {
			name := owner + "/" + repo
			repos[strings.ToLower(name)] = name
		}
	}
	captureRepo := func(raw string) {
		u, ok := parse(raw)
		if ok && (strings.EqualFold(u.Hostname(), "github.com") || strings.EqualFold(u.Hostname(), "www.github.com")) {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 2 && (len(parts) == 2 || parts[2] == "pull" || parts[2] == "issues") &&
				repoRef.MatchString(parts[0]+"/"+parts[1]+"#1") {
				addRepo(parts[0], parts[1])
			}
		}
	}

	for _, link := range set.links {
		captureRepo(link.URL)
	}
	refs := []string{str(payload["subject_ref"])}
	switch related := payload["related_refs"].(type) {
	case []any:
		for _, ref := range related {
			refs = append(refs, str(ref))
		}
	case []string:
		refs = append(refs, related...)
	}
	for _, ref := range refs {
		if raw, ok := strings.CutPrefix(ref, "url:"); ok {
			set.add("", raw, "")
			captureRepo(raw)
		}
	}
	addPR := func(repo, number string) {
		set.add("PR #"+number, fmt.Sprintf("https://github.com/%s/pull/%s", repo, number), "pr")
	}
	for _, field := range fields {
		for _, token := range tokenPattern.FindAllString(field, -1) {
			if match := repoRef.FindStringSubmatch(token); match != nil {
				addRepo(match[1], match[2])
				if match[1] != "." && match[1] != ".." && match[2] != "." && match[2] != ".." {
					addPR(match[1]+"/"+match[2], match[3])
				}
			} else {
				token = trimURLToken(token)
				set.add("", token, "")
				captureRepo(token)
			}
		}
	}
	if len(repos) == 1 {
		for _, repo := range repos {
			for _, field := range fields {
				// PR-shaped substrings in URLs are not standalone references.
				for _, match := range barePR.FindAllStringSubmatch(tokenPattern.ReplaceAllString(field, " "), -1) {
					addPR(repo, match[1])
				}
			}
		}
	}
	if cardURL != nil {
		for _, ref := range refs {
			if strings.HasPrefix(ref, "card:") {
				set.add(ref, cardURL(ref), "card")
			}
		}
	}
	return set.links[:min(len(set.links), MaxAuthored)]
}

func trimURLToken(token string) string {
	for {
		before := token
		token = strings.TrimRight(token, ".,;:!?")
		for _, pair := range []string{"()", "[]", "{}"} {
			if strings.HasSuffix(token, pair[1:]) && strings.Count(token, pair[1:]) > strings.Count(token, pair[:1]) {
				token = strings.TrimSuffix(token, pair[1:])
			}
		}
		if token == before {
			return token
		}
	}
}
