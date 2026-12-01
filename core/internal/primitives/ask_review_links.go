package primitives

import (
	"context"
	"errors"
	"os"
	"strings"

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

func prepareAskReviewLinks(ctx context.Context, payload map[string]any) error {
	if err := askpresentation.ValidateReviewLinks(payload); err != nil {
		return workInvalid(err.Error())
	}
	// This OSS service does not know the web UI's org and workspace slugs.
	// Decide can turn readable card refs into workspace-relative links.
	if links := reviewlinks.Derive(payload, nil); len(links) > 0 {
		payload["review_links"] = reviewlinks.Objects(links)
	}
	mode := os.Getenv("ANX_ASK_REVIEW_LINKS")
	if mode != "warn" && mode != "off" && missingAskReviewLink(ctx, payload) {
		return ErrReviewLinkRequired
	}
	return nil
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
	if event["type"] != "human_attention_requested" || os.Getenv("ANX_ASK_REVIEW_LINKS") != "warn" ||
		!missingAskReviewLink(ctx, asMapValue(event["payload"])) {
		return nil
	}
	return map[string]any{"code": reviewlinks.RequiredCode, "message": reviewlinks.RequiredMessage, "ask_ref": event["ref"]}
}
