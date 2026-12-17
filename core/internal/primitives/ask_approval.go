package primitives

import "strings"

// ApprovalDeclineOption is the second choice ANX adds to an approval ask that
// names only the action to approve. Approval is a binary decision; callers
// need not invent a placeholder alternative to reach two options.
const ApprovalDeclineOption = "Decline — hold this"

// approvalDeclineConsequence explains the added option on the decision face.
const approvalDeclineConsequence = "Nothing proceeds; the requester keeps the work on hold and reports back."

// pairApprovalOption gives an approval ask with one distinct proposal its
// decline option, in response_proposals and, when the caller listed no
// alternatives, in alternatives. It returns the proposals to file.
func pairApprovalOption(payload map[string]any, proposals []string, distinct map[string]bool) []string {
	if strings.TrimSpace(anyStringValue(payload["kind"])) != "approval" || len(distinct) != 1 || distinct[ApprovalDeclineOption] {
		return proposals
	}
	proposals = append(proposals, ApprovalDeclineOption)
	distinct[ApprovalDeclineOption] = true
	raw := make([]any, 0, len(proposals))
	for _, p := range proposals {
		raw = append(raw, p)
	}
	payload["response_proposals"] = raw
	if alts, _ := payload["alternatives"].([]any); len(alts) == 0 {
		payload["alternatives"] = []any{map[string]any{"action": ApprovalDeclineOption, "consequence": approvalDeclineConsequence}}
	}
	return proposals
}
