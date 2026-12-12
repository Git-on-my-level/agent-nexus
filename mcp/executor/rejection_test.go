package executor

import (
	"testing"

	"github.com/Git-on-my-level/agent-nexus/mcp/protocol"
)

func TestWorkspaceRejections(t *testing.T) {
	for _, tc := range []struct {
		status                int
		body, code, workspace string
		retry                 bool
	}{
		{409, `{"error":{"code":"version_conflict","retryable":true}}`, "conflict", "version_conflict", true},
		{422, `{"code":"bad_field","retryable":false}`, "validation_error", "bad_field", false},
	} {
		e := errorFromResponse(tc.status, []byte(tc.body)).(protocol.ToolError)
		if e.JSONRPCCode != protocol.ErrInvalidParams || e.Code != tc.code || e.WorkspaceCode != tc.workspace || e.Retryable == nil || *e.Retryable != tc.retry {
			t.Fatalf("%+v", e)
		}
	}
}
