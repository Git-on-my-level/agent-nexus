package executor

import (
	"testing"

	"github.com/Git-on-my-level/agent-nexus/mcp/protocol"
)

func TestWorkspaceRejections(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }
	for _, tc := range []struct {
		status                      int
		body, code, workspace, hint string
		retry                       *bool
	}{
		{409, `{"error":{"code":"version_conflict","retryable":true}}`, "conflict", "version_conflict", "", boolPtr(true)},
		{409, `{"error":{"code":"conflict","recoverable":true,"hint":"Reload current state and retry."}}`, "conflict", "conflict", "Reload current state and retry.", boolPtr(true)},
		{422, `{"code":"bad_field","retryable":false}`, "validation_error", "bad_field", "", boolPtr(false)},
		{422, `{"error":{"code":"invalid_request"}}`, "validation_error", "invalid_request", "", nil},
	} {
		e := errorFromResponse(tc.status, []byte(tc.body)).(protocol.ToolError)
		if e.JSONRPCCode != protocol.ErrInvalidParams || e.Code != tc.code || e.WorkspaceCode != tc.workspace || e.Hint != tc.hint {
			t.Fatalf("%+v", e)
		}
		if (e.Retryable == nil) != (tc.retry == nil) || (e.Retryable != nil && *e.Retryable != *tc.retry) {
			t.Fatalf("retryable mismatch: got=%v want=%v (%+v)", e.Retryable, tc.retry, e)
		}
	}
}
