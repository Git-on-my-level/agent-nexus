package primitives

import (
	"os"

	"agent-nexus-core/internal/askpolicy"
)

func askLintEnvCap() askpolicy.Level {
	switch mode := os.Getenv("ANX_ASK_LINT"); mode {
	case "enforce", "warn", "off":
		return askpolicy.Level(mode)
	case "":
		return ""
	default:
		// Unknown values fail closed, matching ANX_ASK_REVIEW_LINKS.
		return askpolicy.Enforce
	}
}
