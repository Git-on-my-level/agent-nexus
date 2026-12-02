package primitives

import (
	"context"
	"errors"
	"os"
	"strings"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-core/internal/askpresentation"
	"agent-nexus-reviewlinks"
)

var ErrReviewLinkRequired = errors.New(reviewlinks.RequiredMessage)

type humanAskRequesterKey struct{}

// WithHumanAskRequester exempts an authenticated human from agent authoring
// policy. Request payloads cannot grant this exemption.
func WithHumanAskRequester(ctx context.Context) context.Context {
	return context.WithValue(ctx, humanAskRequesterKey{}, true)
}

func deriveAskReviewLinks(payload map[string]any) error {
	if err := askpresentation.ValidateReviewLinks(payload); err != nil {
		return workInvalid(err.Error())
	}
	// This OSS service does not know the web UI's org and workspace slugs.
	// Decide can turn readable card refs into workspace-relative links.
	if links := reviewlinks.Derive(payload, nil); len(links) > 0 {
		payload["review_links"] = reviewlinks.Objects(links)
	}
	return nil
}

// askReviewLinksMode is warn by default so the first release reports missing
// links without rejecting agent-filed asks. Set ANX_ASK_REVIEW_LINKS=enforce
// to reject, or off to stay silent. Unknown values stay fail-closed.
func askReviewLinksMode() string {
	switch mode := os.Getenv("ANX_ASK_REVIEW_LINKS"); mode {
	case "enforce", "warn", "off":
		return mode
	case "":
		return "warn"
	default:
		return "enforce"
	}
}

func missingAskReviewLink(ctx context.Context, payload map[string]any) bool {
	human, _ := ctx.Value(humanAskRequesterKey{}).(bool)
	if human || reviewlinks.ValidWaiver(anyStringValue(payload["review_links_waived"])) || !reviewlinks.NeedsReview(payload) {
		return false
	}
	if strings.TrimSpace(anyStringValue(payload["batch_id"])) != "" &&
		len(reviewlinks.Effective(asMapValue(payload["batch_context"]))) > 0 {
		return false
	}
	return len(reviewlinks.Effective(payload)) == 0
}

// AskReviewLinkWarning is attached to the creation receipt, including replay.
// Derived links have already been stored, so no prose derivation is needed.
func AskReviewLinkWarning(ctx context.Context, event map[string]any) map[string]any {
	if event["type"] != "human_attention_requested" || askReviewLinksMode() != "warn" ||
		!missingAskReviewLink(ctx, asMapValue(event["payload"])) {
		return nil
	}
	return map[string]any{"code": reviewlinks.RequiredCode, "message": reviewlinks.RequiredMessage, "ask_ref": event["ref"]}
}

func effectiveAskReviewLinks(payload map[string]any) []reviewlinks.Link {
	links := reviewlinks.Effective(payload)
	if strings.TrimSpace(anyStringValue(payload["batch_id"])) != "" {
		links = append(links, reviewlinks.Effective(asMapValue(payload["batch_context"]))...)
	}
	return links
}

// AskReviewLintWarning keeps the legacy warning receipt shape for callers
// that have not adopted structured findings.
func AskReviewLintWarning(event map[string]any, lint asklint.Result) map[string]any {
	for _, f := range lint.Findings {
		if f.Code == reviewlinks.RequiredCode && !f.Waived && f.Level == askpolicy.Warn {
			return map[string]any{"code": f.Code, "message": f.Message, "ask_ref": event["ref"]}
		}
	}
	return nil
}
