package app

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"agent-nexus-cli/internal/errnorm"
)

// askApprovalDeclineOption matches core's primitives.ApprovalDeclineOption:
// the second option of an approval that names only the action to approve.
const askApprovalDeclineOption = "Decline — hold this"

const askApprovalDeclineConsequence = "Nothing proceeds; the requester keeps the work on hold and reports back."

// askSubjectKeyShape matches core's subject_key rule: namespace:value, no
// spaces, at most 256 characters, such as github:pr:owner/repo#119.
var askSubjectKeyShape = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,31}:[^\s]+$`)

// askShape is what an ask decides (subject_key) and whether it is a binary
// approval, from flags or --from-file frontmatter.
type askShape struct {
	subjectKey string
	approval   bool
}

func readAskShape(kind string, keyFlag trackedString, approvalFlag trackedBool, fm humanAttentionFileFrontmatter, fromFile bool) (askShape, error) {
	if fromFile && (keyFlag.set || approvalFlag.set) {
		return askShape{}, errnorm.Usage("invalid_request", "--from-file cannot be combined with --subject-key or --approval; put subject_key or approval: true in frontmatter")
	}
	shape := askShape{subjectKey: strings.TrimSpace(keyFlag.value), approval: approvalFlag.value}
	if fromFile {
		shape = askShape{subjectKey: strings.TrimSpace(fm.SubjectKey), approval: fm.Approval || strings.EqualFold(fm.Kind, "approval")}
	}
	if shape.approval && kind != "ask" {
		return askShape{}, errnorm.Usage("invalid_request", "--approval applies to anx ask only")
	}
	if shape.subjectKey != "" && (utf8.RuneCountInString(shape.subjectKey) > 256 || !askSubjectKeyShape.MatchString(shape.subjectKey)) {
		return askShape{}, errnorm.Usage("invalid_request", "--subject-key must be namespace:value without spaces, such as github:pr:owner/repo#119, multica:SCA-9426 or loop:loop-audit")
	}
	return shape, nil
}

// pairApproval gives an approval that names one action its decline option,
// so the caller need not invent a placeholder alternative.
func (s askShape) pairApproval(p *askPresentation, proposals []any) []any {
	if !s.approval {
		return proposals
	}
	distinct := map[string]bool{}
	for _, option := range proposals {
		if text := strings.TrimSpace(anyString(option)); text != "" {
			distinct[text] = true
		}
	}
	if len(distinct) != 1 || distinct[askApprovalDeclineOption] {
		return proposals
	}
	if len(p.Alternatives) == 0 {
		p.Alternatives = []askAlternative{{Action: askApprovalDeclineOption, Consequence: askApprovalDeclineConsequence}}
	}
	return append(proposals, askApprovalDeclineOption)
}

// apply records the shape on an ask payload or preview. Omitted fields stay
// absent, so asks filed without them are unchanged.
func (s askShape) apply(payload map[string]any) {
	if s.subjectKey != "" {
		payload["subject_key"] = s.subjectKey
	}
	if s.approval {
		payload["kind"] = "approval"
	}
}
