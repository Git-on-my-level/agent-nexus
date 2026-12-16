package app

import (
	"fmt"
	"strings"

	"agent-nexus-cli/internal/errnorm"

	"gopkg.in/yaml.v3"
)

type humanAttentionFileFrontmatter struct {
	Topic   string `yaml:"topic"`
	Default string `yaml:"default"`
	By      string `yaml:"by"`

	Again               bool                `yaml:"again"`
	WhyDifferent        string              `yaml:"why_different"`
	Facets              map[string]string   `yaml:"facets"`
	LintWaivers         []map[string]string `yaml:"lint_waivers"`
	askPresentation     `yaml:",inline"`
	Evidence            []askEvidenceLink `yaml:"evidence"`
	Supersedes          string            `yaml:"supersedes"`
	fileViolations      []string          // collected, never returned one at a time
	Title               string            `yaml:"title"`
	SubjectRef          string            `yaml:"subject_ref"`
	ThreadID            string            `yaml:"thread_id"`
	Refs                []string          `yaml:"refs"`
	RequestID           string            `yaml:"request_id"`
	RequesterActorID    string            `yaml:"requester_actor_id"`
	RequesterAgentID    string            `yaml:"requester_agent_id"`
	RequesterLabel      string            `yaml:"requester_label"`
	RecommendedResponse string            `yaml:"recommended_response"`
	Proposals           []string          `yaml:"proposals"`
	CoverageHint        string            `yaml:"coverage_hint"`
	Severity            string            `yaml:"severity"`
	Kind                string            `yaml:"kind"`
	SubjectKey          string            `yaml:"subject_key"`
	Approval            bool              `yaml:"approval"`
}

func splitHumanAttentionMarkdown(content string) (yamlSource string, body string, err error) {
	content = strings.TrimPrefix(content, "\uFEFF")
	lines := strings.Split(content, "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", fmt.Errorf("file must start with YAML frontmatter delimited by ---")
	}
	var yamlLines []string
	i := 1
	for i < len(lines) {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) == "---" {
			break
		}
		yamlLines = append(yamlLines, line)
		i++
	}
	if i >= len(lines) {
		return "", "", fmt.Errorf("unclosed YAML frontmatter (missing closing ---)")
	}
	body = strings.TrimSpace(strings.Join(append([]string{}, lines[i+1:]...), "\n"))
	return strings.Join(yamlLines, "\n"), body, nil
}

func (a *App) loadHumanAttentionFromMarkdownFile(path string, expectedKind string, preview bool) (humanAttentionFileFrontmatter, string, []any, error) {
	var empty humanAttentionFileFrontmatter
	data, err := a.readInputFile(path)
	if err != nil {
		return empty, "", nil, err
	}
	yamlSrc, body, err := splitHumanAttentionMarkdown(string(data))
	if err != nil {
		return empty, "", nil, errnorm.Usage("invalid_request", err.Error())
	}
	var fm humanAttentionFileFrontmatter
	if err := yaml.Unmarshal([]byte(yamlSrc), &fm); err != nil {
		return empty, "", nil, errnorm.Usage("invalid_request", fmt.Sprintf("frontmatter YAML: %v", err))
	}
	fm.Title = strings.TrimSpace(fm.Title)
	fm.SubjectRef = strings.TrimSpace(fm.SubjectRef)
	fm.ThreadID = strings.TrimSpace(fm.ThreadID)
	fm.RequestID = strings.TrimSpace(fm.RequestID)
	fm.RequesterActorID = strings.TrimSpace(fm.RequesterActorID)
	fm.RequesterAgentID = strings.TrimSpace(fm.RequesterAgentID)
	fm.RequesterLabel = strings.TrimSpace(fm.RequesterLabel)
	if fm.Recommendation != nil {
		fm.RecommendedResponse = firstNonEmpty(fm.RecommendedResponse, fm.Recommendation.Action)
	}
	fm.RecommendedResponse = strings.TrimSpace(fm.RecommendedResponse)
	for _, alt := range fm.Alternatives {
		fm.Proposals = append(fm.Proposals, alt.Action)
	}
	fm.CoverageHint = strings.TrimSpace(fm.CoverageHint)
	fm.Severity = strings.TrimSpace(fm.Severity)
	fm.Kind = strings.TrimSpace(fm.Kind)
	for i := range fm.Refs {
		fm.Refs[i] = strings.TrimSpace(fm.Refs[i])
	}
	var proposals []string
	for _, p := range fm.Proposals {
		if s := strings.TrimSpace(p); s != "" {
			proposals = append(proposals, s)
		}
	}
	fm.Proposals = proposals

	// These, and a missing recommendation, are reported with every other
	// violation (fileViolations), in preview and on submit.
	if fm.Title == "" {
		fm.fileViolations = append(fm.fileViolations, "title is required in the frontmatter")
	}
	if fm.Kind != "" && !strings.EqualFold(fm.Kind, expectedKind) && !(strings.EqualFold(fm.Kind, "approval") && expectedKind == "ask") {
		fm.fileViolations = append(fm.fileViolations, fmt.Sprintf("kind %q does not match anx %s", fm.Kind, expectedKind))
	}

	responseProposals, err := buildCLIHumanAttentionResponseProposals(fm.RecommendedResponse, fm.Proposals)
	if err != nil {
		responseProposals = nil
		for _, option := range append([]string{fm.RecommendedResponse}, fm.Proposals...) {
			if strings.TrimSpace(option) != "" {
				responseProposals = append(responseProposals, option)
			}
		}
	}
	return fm, body, responseProposals, nil
}
