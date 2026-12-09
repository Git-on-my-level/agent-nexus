package askpolicy

import (
	"slices"
	"time"
)

// Relaxes conservatively identifies any change that can remove a requirement,
// delay enforcement or allow an automatic ruling previously disallowed.
func Relaxes(before, after Rules) bool {
	beforeBatchLevel, afterBatchLevel := before.Ask.Batching.Level, after.Ask.Batching.Level
	beforeBatchMode, afterBatchMode := beforeBatchLevel, afterBatchLevel
	if beforeBatchMode == "" {
		beforeBatchMode = before.Lint.Mode
	}
	if afterBatchMode == "" {
		afterBatchMode = after.Lint.Mode
	}

	// Naming a new ops agent grants it withdrawal power over other agents' proposals.
	if Rank(after.Lint.Mode) < Rank(before.Lint.Mode) ||
		(after.OpsAgent() != "" && after.OpsAgent() != before.OpsAgent()) ||
		Rank(after.Lint.QualityBase()) < Rank(before.Lint.QualityBase()) ||
		(before.Ask.Provenance == "require" && after.Ask.Provenance != "require") ||
		after.Lint.EnforceAfter > before.Lint.EnforceAfter ||
		removed(before.Ask.Require, after.Ask.Require) ||
		removed(before.Ask.ApprovalTopics, after.Ask.ApprovalTopics) ||
		removed(after.Lint.ExemptRequesters, before.Lint.ExemptRequesters) ||
		raised(before.Ask.MaxTitleChars, after.Ask.MaxTitleChars) ||
		raised(before.Ask.MaxWords, after.Ask.MaxWords) ||
		raised(before.Ask.MaxAlternatives, after.Ask.MaxAlternatives) ||
		raised(Duration(before.Ask.MaxBy), Duration(after.Ask.MaxBy)) ||
		Duration(after.Ask.DefaultAfter) > Duration(before.Ask.DefaultAfter) ||
		reviewRank(after.Ask.ReviewLink.RequiredFor) < reviewRank(before.Ask.ReviewLink.RequiredFor) ||
		acceptedMore(before.Ask.ReviewLink.AcceptKinds, after.Ask.ReviewLink.AcceptKinds) ||
		raised(before.Ask.Batching.MinGroup, after.Ask.Batching.MinGroup) ||
		!slices.Equal(before.Ask.Batching.GroupBy, after.Ask.Batching.GroupBy) ||
		Rank(afterBatchMode) < Rank(beforeBatchMode) ||
		(beforeBatchLevel == "" && afterBatchLevel == Off) ||
		autoRank(after.Rulings.AutoResolve) > autoRank(before.Rulings.AutoResolve) ||
		after.Rulings.MaxHistoryShare > before.Rulings.MaxHistoryShare ||
		after.Rulings.MinAgreement < before.Rulings.MinAgreement ||
		after.Rulings.MaxActiveMatchers > before.Rulings.MaxActiveMatchers {
		return true
	}
	for _, code := range Codes {
		if code == "recently_skipped" || code == "duplicate_other_requester" {
			continue
		}
		future := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		if Rank(after.Lint.Effective(code, after.Lint.RuleBase(code), future, "")) < Rank(before.Lint.Effective(code, before.Lint.RuleBase(code), future, "")) ||
			(before.Lint.Waivable[code] == false && explicitFalse(before.Lint.Waivable, code) && !explicitFalse(after.Lint.Waivable, code)) {
			return true
		}
	}
	return false
}

func removed(before, after []string) bool {
	for _, value := range before {
		if !slices.Contains(after, value) {
			return true
		}
	}
	return false
}

func raised[T ~int | ~int64](before, after T) bool {
	return before > 0 && (after == 0 || after > before)
}

func acceptedMore(before, after []string) bool {
	return len(before) > 0 && (len(after) == 0 || removed(after, before))
}

func explicitFalse(values map[string]bool, code string) bool {
	value, exists := values[code]
	return exists && !value
}

func reviewRank(s string) int {
	switch s {
	case "all":
		return 2
	case "approval":
		return 1
	default:
		return 0
	}
}

func autoRank(s string) int {
	switch s {
	case "answer_reversible":
		return 2
	case "tell":
		return 1
	default:
		return 0
	}
}
