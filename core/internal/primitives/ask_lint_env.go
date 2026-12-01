package primitives

import (
	"os"

	"agent-nexus-core/internal/askpolicy"
)

func askLintEnvCap() askpolicy.Level {
	return askpolicy.Level(os.Getenv("ANX_ASK_LINT"))
}
